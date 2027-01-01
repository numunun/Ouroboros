package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os/exec"
	"slices"
	"strings"
	"time"

	"ouroboros/launcher/kit"
)

// ---- 상태 바꾸기

// enter 는 from 상태일 때만 to 로 바꾼다. 단추를 두 번 눌러도 한 번만 일어나게.
func (h *Host) enter(from, to string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.st.Phase != from {
		return false
	}
	h.st.Phase, h.st.Bad, h.st.Done, h.st.Total = to, false, 0, 0
	return true
}

func (h *Host) say(msg string) {
	h.mu.Lock()
	h.st.Message, h.st.Bad, h.st.Done, h.st.Total = msg, false, 0, 0
	h.mu.Unlock()
	log.Print(msg)
}

func (h *Host) progress(done, total int64) {
	h.mu.Lock()
	h.st.Done, h.st.Total = done, total
	h.mu.Unlock()
}

// rest: 할 일을 마치고 꺼진 상태로 돌아간다
func (h *Host) rest(err error, msg string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.st.Phase, h.st.Message, h.st.Bad, h.st.Confirm, h.st.Done, h.st.Total = "off", msg, err != nil, false, 0, 0
	if err != nil {
		h.st.Message = err.Error()
	}
}

func (h *Host) note(line string) {
	if line == "" {
		return
	}
	h.mu.Lock()
	h.st.Log = append(h.st.Log, time.Now().Format("15:04:05 ")+line)
	if n := len(h.st.Log) - 200; n > 0 {
		h.st.Log = h.st.Log[n:]
	}
	h.mu.Unlock()
}

// ---- 켜고 끄기

func (h *Host) begin() error {
	if !h.agreed() {
		return errors.New("이용 약관에 먼저 동의해 주세요.")
	}
	if !h.enter("off", "preparing") && !h.enter("setup", "preparing") {
		return errors.New("이미 켜져 있거나 준비하는 중이에요.")
	}
	h.mu.Lock()
	h.stop = false
	h.mu.Unlock()
	go h.run()
	return nil
}

func (h *Host) run() {
	if err := h.prepare(); err != nil {
		h.rest(err, "")
		return
	}
	h.say("지난 월드를 백업하는 중")
	if err := h.backup(); err != nil {
		log.Printf("백업 실패: %v", err)
		h.note("백업하지 못했어요: " + err.Error())
	}
	game, web := h.ports()
	for _, p := range []string{game, web} {
		if err := portFree(p); err != nil {
			h.rest(explain(err, fmt.Sprintf("%s번 포트를 다른 프로그램이 쓰고 있어요. 이미 켜진 서버가 있는지 확인해 주세요.", p)), "")
			return
		}
	}
	message := "서버를 켜는 중"
	for quick := 0; ; {
		began := time.Now()
		err := h.launch(message)
		h.mu.Lock()
		stop := h.stop
		h.mu.Unlock()
		if stop {
			h.rest(nil, "서버를 껐어요.")
			return
		}
		log.Printf("서버가 예기치 않게 꺼짐: %v", err)
		if quick++; time.Since(began) > 2*time.Minute {
			quick = 1
		}
		if quick >= 3 {
			h.rest(errors.New("서버가 켜지다가 계속 꺼져요. 서버 폴더의 logs/latest.log에 이유가 적혀 있어요."), "")
			return
		}
		message = "서버가 갑자기 꺼져서 다시 켜는 중"
		h.note("서버가 갑자기 꺼졌어요")
		for range 30 { // 3초 쉬고 다시. 그 사이 끄기를 누르면 멈춘다
			h.mu.Lock()
			stop = h.stop
			h.mu.Unlock()
			if stop {
				h.rest(nil, "서버를 껐어요.")
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
}

// portFree: IPv4 로만 쓰고 있는 프로그램도 있어서 직접 접속도 해 본다
func portFree(port string) error {
	if c, err := net.DialTimeout("tcp", "127.0.0.1:"+port, time.Second); err == nil {
		c.Close()
		return errors.New("이미 응답하는 프로그램이 있음")
	}
	ln, err := net.Listen("tcp", ":"+port)
	if err != nil {
		return err
	}
	return ln.Close()
}

func (h *Host) args() []string {
	h.mu.Lock()
	mem := h.cfg.MemoryGB
	h.mu.Unlock()
	return []string{fmt.Sprintf("-Xms%dG", min(2, mem)), fmt.Sprintf("-Xmx%dG", mem),
		"-XX:+UseG1GC", "-XX:+ParallelRefProcEnabled", "-XX:MaxGCPauseMillis=200", "-XX:+DisableExplicitGC",
		"-Dfile.encoding=UTF-8", "-Dstdin.encoding=UTF-8", "-Dstdout.encoding=UTF-8", "-Dstderr.encoding=UTF-8",
		"-Dterminal.jline=false", "-Dterminal.ansi=false", "-jar", h.paper().File, "--nogui"}
}

// launch 는 서버를 한 번 켜고 꺼질 때까지 기다린다.
func (h *Host) launch(message string) error {
	cmd := exec.Command(h.java, h.args()...)
	cmd.Dir = h.server()
	kit.HideWindow(cmd)
	stdin, err1 := cmd.StdinPipe()
	out, err2 := cmd.StdoutPipe()
	if err := errors.Join(err1, err2); err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	exited := make(chan struct{})

	h.mu.Lock()
	if h.stop {
		h.mu.Unlock()
		return nil
	}
	if err := cmd.Start(); err != nil {
		h.mu.Unlock()
		return err
	}
	h.cmd, h.stdin, h.exited = cmd, stdin, exited
	h.players, h.knocks, h.con.inGame = map[string]bool{}, nil, false
	h.st.Phase, h.st.Message, h.st.Bad = "starting", message, false
	h.mu.Unlock()

	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		h.line(sc.Text())
	}
	io.Copy(io.Discard, out) // 너무 긴 줄에서 멈췄어도 서버가 막히지 않게
	err := cmd.Wait()
	h.mu.Lock()
	h.cmd, h.stdin = nil, nil
	h.players, h.con.inGame = map[string]bool{}, false
	h.mu.Unlock()
	close(exited)
	return err
}

func (h *Host) line(raw string) {
	h.mu.Lock()
	ev, shown := h.con.read(raw)
	for w := range h.waiters {
		select {
		case w <- raw:
		default:
		}
	}
	switch ev.kind {
	case "ready":
		if h.st.Phase == "starting" {
			h.st.Phase, h.st.Message = "on", ""
		}
	case "knock":
		h.knocks = append(without(h.knocks, ev.name), ev.name)
		h.knocks = h.knocks[max(0, len(h.knocks)-maxPlayers):]
	case "join":
		h.knocks = without(h.knocks, ev.name)
		h.players[ev.name] = true
		h.st.Message, h.st.Bad = "", false // 인원이 모자란다는 안내가 남지 않게
	case "leave":
		delete(h.players, ev.name)
		if h.st.Phase == "on" {
			h.st.Message, h.st.Bad = "", false
		}
	case "begin", "end":
		h.st.Message, h.st.Bad, h.asked = "", false, time.Time{}
	case "reply":
		// 시작이 거절된 이유일 수 있다. 이어하기가 되면 사슬 순서가 먼저 찍히므로 잠시 기다려 본다.
		if asked := h.asked; !asked.IsZero() && time.Since(asked) < 5*time.Second {
			time.AfterFunc(1500*time.Millisecond, func() {
				h.mu.Lock()
				defer h.mu.Unlock()
				if h.asked == asked && !h.con.inGame && h.st.Phase == "on" {
					h.st.Message, h.st.Bad, h.asked = ev.name, true, time.Time{}
				}
			})
		}
	}
	h.mu.Unlock()
	h.note(shown)
}

func (h *Host) send(cmdline string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stdin == nil {
		return false
	}
	_, err := io.WriteString(h.stdin, cmdline+"\n")
	return err == nil
}

// waitLine 은 action 뒤에 서버가 want 를 찍을 때까지 기다린다.
func (h *Host) waitLine(want string, timeout time.Duration, action func()) bool {
	ch := make(chan string, 256)
	h.mu.Lock()
	h.waiters[ch] = true
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.waiters, ch)
		h.mu.Unlock()
	}()
	action()
	deadline := time.After(timeout)
	for {
		select {
		case l := <-ch:
			if strings.Contains(l, want) {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

// shutdown 은 저장하고 끈 다음 돌아온다. 게임 중이면 플러그인이 이어 갈 수 있게 저장한다.
func (h *Host) shutdown(patience time.Duration) {
	h.mu.Lock()
	h.stop = true
	cmd, exited := h.cmd, h.exited
	if cmd != nil {
		h.st.Phase, h.st.Message, h.st.Bad, h.st.Confirm = "stopping", "저장하고 끄는 중", false, false
	}
	h.mu.Unlock()
	if cmd == nil {
		return
	}
	h.send("stop")
	select {
	case <-exited:
	case <-time.After(patience):
		log.Printf("%s 이 지나도 안 꺼져서 강제로 끔", patience)
		cmd.Process.Kill()
		<-exited
	}
}

// ---- 게임과 명령

func (h *Host) game(what string) error {
	h.mu.Lock()
	on, inGame := h.st.Phase == "on", h.con.inGame
	if on {
		h.asked, h.st.Message, h.st.Bad = time.Now(), "", false
	}
	h.mu.Unlock()
	switch {
	case !on:
		return errors.New("서버가 켜진 다음에 할 수 있어요.")
	case inGame != (what == "stop"):
		return errors.New("지금은 할 수 없어요.")
	}
	h.send("ouro " + what)
	return nil
}

// answer: 허용 목록에 없어 거절된 사람을 들여보내거나(ok) 목록에서 지운다
func (h *Host) answer(name string, ok bool) error {
	h.mu.Lock()
	known := slices.Contains(h.knocks, name)
	h.knocks = without(h.knocks, name)
	h.mu.Unlock()
	if !known {
		return errors.New("들어오려고 한 사람이 아니에요.")
	}
	if !ok {
		return nil
	}
	if err := h.command("whitelist add " + name); err != nil {
		return err
	}
	h.say(name + " 님을 허용했어요. 다시 접속하라고 알려 주세요.")
	return nil
}

func without(names []string, name string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == name })
}

func (h *Host) command(text string) error {
	text = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), "/"))
	if text == "" || strings.ContainsAny(text, "\r\n") {
		return errors.New("명령어를 한 줄로 넣어 주세요.")
	}
	if text == "stop" { // 끄기 단추와 같게. 그냥 보내면 튕긴 줄 알고 다시 켠다
		go h.shutdown(3 * time.Minute)
		return nil
	}
	if !h.send(text) {
		return errors.New("서버가 꺼져 있어요.")
	}
	h.note("> " + text)
	return nil
}
