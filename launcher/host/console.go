package main

import (
	"regexp"
	"strings"
)

// 서버 콘솔에는 누가 누구를 잡았는지가 그대로 찍힌다. 운영자도 참가자일 수 있으므로
// 게임 중에는 오류와 경고만, 그것도 사람 이름이 없는 줄만 화면에 내보낸다.
// 자세한 기록은 서버 폴더의 logs 에 남는다.

var (
	linePattern  = regexp.MustCompile(`^\[[\d:]+ (INFO|WARN|ERROR|FATAL)\]: (.*)$`)
	joinPattern  = regexp.MustCompile(`^(\S{1,32})\[.*\] logged in with entity id `)
	leavePattern = regexp.MustCompile(`^(\S{1,32}) lost connection: `)
	knockPattern = regexp.MustCompile(`^(\w{1,16}) \(.*\) lost connection: You are not white-listed on this server!$`)
	// 들어옴, 나감은 위에서 따로 알린다
	noisePattern = regexp.MustCompile(`^System chat: \S+ (joined|left) the game$|^Disconnecting .*: You are not white-listed on this server!$`)
	donePattern  = regexp.MustCompile(`^Done \(.*\)! For help`)
	ansi         = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")
)

const (
	pluginLog  = "[Ouroboros] " // 플러그인 로그
	pluginChat = "[꼬리잡기] "      // 플러그인이 사람에게 보내는 안내
)

type event struct {
	kind string // ready join leave knock begin end reply
	name string
}

// console 은 서버 출력 한 줄씩을 읽어 일어난 일과 보여 줄 문장을 가려낸다.
type console struct {
	inGame bool
	names  map[string]bool // 한 번이라도 들어온 사람
	showed bool            // 바로 앞 줄을 보여 줬는지. 오류 뒤에 딸린 줄에 쓴다
}

func (c *console) read(raw string) (ev event, shown string) {
	raw = ansi.ReplaceAllString(strings.TrimRight(raw, "\r\n"), "")
	m := linePattern.FindStringSubmatch(raw)
	if m == nil {
		if c.showed && c.safe(raw) {
			return event{}, raw
		}
		return event{}, ""
	}
	level, text := m[1], m[2]
	c.showed = false

	if level == "INFO" {
		switch {
		case donePattern.MatchString(text):
			return event{kind: "ready"}, "서버가 켜졌어요"
		case joinPattern.MatchString(text):
			name := joinPattern.FindStringSubmatch(text)[1]
			c.names[name] = true
			return event{"join", name}, c.lobby(name + " 들어옴")
		case leavePattern.MatchString(text):
			name := leavePattern.FindStringSubmatch(text)[1]
			if !c.names[name] {
				return event{}, "" // 들어오기 전에 끊긴 연결
			}
			return event{"leave", name}, c.lobby(name + " 나감")
		case knockPattern.MatchString(text): // 허용 목록에 없으니 참가자가 아니다. 게임 중에 보여도 새는 것이 없다
			name := knockPattern.FindStringSubmatch(text)[1]
			return event{"knock", name}, name + " 님이 들어오려고 했어요"
		case noisePattern.MatchString(text):
			return event{}, ""
		case strings.HasPrefix(text, pluginLog+"게임 시작:"), strings.HasPrefix(text, pluginLog+"게임 이어하기:"):
			c.inGame = true
			return event{kind: "begin"}, "게임을 시작했어요"
		case text == pluginLog+"게임 종료":
			c.inGame = false
			return event{kind: "end"}, "게임이 끝났어요"
		case strings.HasPrefix(text, pluginChat):
			return event{"reply", strings.TrimPrefix(text, pluginChat)}, ""
		case c.inGame, strings.HasPrefix(text, pluginLog):
			return event{}, ""
		}
		return event{}, strings.TrimPrefix(text, "System chat: ")
	}
	if !c.safe(text) {
		return event{}, ""
	}
	c.showed = true
	return event{}, text
}

func (c *console) lobby(s string) string {
	if c.inGame {
		return ""
	}
	return s
}

func (c *console) safe(text string) bool {
	if !c.inGame {
		return true
	}
	for name := range c.names {
		if strings.Contains(text, name) {
			return false
		}
	}
	return true
}
