package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestConsoleHidesGame(t *testing.T) {
	c := console{names: map[string]bool{}}
	feed := func(line string) (string, string) {
		ev, shown := c.read(line)
		return ev.kind, shown
	}
	for _, x := range []struct{ line, kind, shown string }{
		{`[12:00:00 INFO]: Done (8.123s)! For help, type "help"`, "ready", "서버가 켜졌어요"},
		{"[12:00:01 INFO]: Steve[/192.168.0.9:50123] logged in with entity id 12 at ([world]0.5, 64.0, 0.5)", "join", "Steve 들어옴"},
		{"[12:00:01 INFO]: Alex[/192.168.0.8:50124] logged in with entity id 13 at ([world]0.5, 64.0, 0.5)", "join", "Alex 들어옴"},
		{"[12:00:02 INFO]: /203.0.113.5:4444 lost connection: Disconnected", "", ""},
		{"[12:00:02 INFO]: <Steve> [Ouroboros] 게임 시작: 5명", "", "<Steve> [Ouroboros] 게임 시작: 5명"}, // 채팅으로 속일 수 없다
		{"\x1b[32m[12:00:03 INFO]: Made Steve a server operator\x1b[0m", "", "Made Steve a server operator"},
		{"[12:00:03 INFO]: System chat: Steve joined the game", "", ""},
		{"[12:00:03 INFO]: Disconnecting Noor (/192.168.0.7:50125): You are not white-listed on this server!", "", ""},
		{"[12:00:03 INFO]: Noor (/192.168.0.7:50125) lost connection: You are not white-listed on this server!", "knock", "Noor 님이 들어오려고 했어요"},
		{"[12:00:03 INFO]: <Steve> Noor (/1) lost connection: You are not white-listed on this server!", "", "<Steve> Noor (/1) lost connection: You are not white-listed on this server!"},
		{"[12:00:03 INFO]: System chat: Added Noor to the whitelist", "", "Added Noor to the whitelist"},
		{"[12:00:04 INFO]: [꼬리잡기] 최소 2명이 필요합니다. (현재 1명)", "reply", ""},
		{"[12:00:05 INFO]: [Ouroboros] 게임 시작: 2명", "begin", "게임을 시작했어요"},
		{"[12:30:00 INFO]: [Ouroboros] [death] Alex(GOLD) ← Steve(RED) 직접 : CAPTURE", "", ""},
		{"[12:30:00 INFO]: [꼬리잡기] 먹이사슬: 빨강 ▶ 노랑 ↻", "reply", ""},
		{"[12:30:01 INFO]:  · 빨강 주인 Steve / 노예 Alex", "", ""},
		{"[12:30:02 INFO]: [Ouroboros] GOLD 주인 10분 미접속 → RED 에 넘김", "", ""},
		{"[12:30:03 INFO]: [Ouroboros] [body] Alex(GOLD) ← Steve(RED) 나간 몸 : CAPTURE", "", ""},
		{"[12:30:03 INFO]: Alex lost connection: Disconnected", "leave", ""},
		{"[12:30:04 WARN]: Steve moved too quickly! 12.0,0.0,40.0", "", ""},
		{"[12:30:05 WARN]: Can't keep up! Is the server overloaded?", "", "Can't keep up! Is the server overloaded?"},
		{"[12:30:06 ERROR]: [Ouroboros] 게임 저장 실패: 디스크가 가득 참", "", "[Ouroboros] 게임 저장 실패: 디스크가 가득 참"},
		{"	at numunun.ouroboros.game.SaveService.save(SaveService.kt:80)", "", "	at numunun.ouroboros.game.SaveService.save(SaveService.kt:80)"},
		{"[13:00:00 INFO]: [Ouroboros] 게임 종료", "end", "게임이 끝났어요"},
	} {
		if kind, shown := feed(x.line); kind != x.kind || shown != x.shown {
			t.Errorf("%q\n  받음 %q %q\n  기대 %q %q", x.line, kind, shown, x.kind, x.shown)
		}
	}
}

func TestProperties(t *testing.T) {
	text := "#설명\r\nmotd=hi\r\nserver-port=25570\r\n"
	if got := property(text, "server-port", "25565"); got != "25570" {
		t.Errorf("포트: %q", got)
	}
	if got := property(text, "level-name", "world"); got != "world" {
		t.Errorf("기본값: %q", got)
	}
	if got := escape("꼬리 a"); !strings.HasPrefix(got, `\uaf2c`) || !strings.HasSuffix(got, " a") {
		t.Errorf("이스케이프: %q", got)
	}
}

func TestDefaultsKeepExisting(t *testing.T) {
	h := &Host{dir: t.TempDir()}
	if err := h.defaults(); err != nil {
		t.Fatal(err)
	}
	if game, web := h.ports(); game != "25565" || web != webPort {
		t.Errorf("처음 만든 포트: %s %s", game, web)
	}
	config := h.server("plugins", "Ouroboros", "config.yml")
	full := "# 웹\nweb:\n  # 켜기\n  enabled: true\n  # 포트\n  port: 8080\nsave:\n  port: 1\n"
	os.WriteFile(config, []byte(full), 0o644)
	if err := h.defaults(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(config); string(b) != full {
		t.Error("있던 설정을 덮어씀")
	}
	if _, web := h.ports(); web != "8080" {
		t.Errorf("바꾼 웹 포트: %s", web)
	}
	if h.agreed() {
		t.Error("동의하지 않았는데 동의한 것으로 봄")
	}
}

func TestClosingWindow(t *testing.T) {
	h := &Host{}
	if quit, again := h.closed(); !quit || again {
		t.Error("서버가 꺼져 있으면 바로 끝나야 함")
	}
	h.cmd = &exec.Cmd{}
	if quit, again := h.closed(); quit || !again || !h.st.Confirm {
		t.Error("서버가 켜져 있으면 창을 다시 띄워 물어봐야 함")
	}
}
