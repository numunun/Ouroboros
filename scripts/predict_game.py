#!/usr/bin/env python3
"""게임이 어떻게 흘러갈지 어림잡는 모의 경기. 보더 단계나 인원을 바꾸기 전에 돌려 본다.

규칙(사슬, 복속, 목표 넘어가기, 둘만 남으면 서로 목표, 보더 일정, 흩어 놓기)은 플러그인 기본값과 같다.
사람이 하는 일(준비 시간, 이동 속도, 한 번 마주쳤을 때 잡을 확률)은 STYLES 의 어림값이다.
그래서 정확한 시각보다 인원과 보더를 바꿨을 때의 차이를 보는 용도다.

사용: scripts/predict_game.py [--players 8,16] [--games 300] [--size 20000] [--json 파일]"""
import argparse, json, math, random, statistics
from multiprocessing import Pool

SIZE = 20000.0
PHASES = [(1800, 8000.0, 3600), (600, 3000.0, 2400), (600, 800.0, 1800), (300, 200.0, 900)]  # 대기, 지름, 축소 시간
STEP = 20          # 한 번에 흐르는 초
LIMIT = 6 * 3600   # 이때까지 안 끝나면 그만둔다
SIGHT = 60         # 이 안이면 마주친 것으로 본다

# 준비(분), 목표 쪽으로 실제 다가가는 속도(블록/초), 사냥에 쓰는 시간 비율, 1:1 로 마주쳤을 때 잡을 확률
STYLES = {
    "느긋": dict(prep=(40, 70), speed=3.0, duty=0.35, catch=0.30),
    "보통": dict(prep=(25, 50), speed=3.8, duty=0.55, catch=0.42),
    "공격": dict(prep=(12, 30), speed=4.6, duty=0.80, catch=0.55),
}


def border(t, size):
    """시각 t 의 보더 지름"""
    now = size
    for wait, to, over in PHASES:
        if t < wait:
            return now
        t -= wait
        if t < over:
            return now + (min(to, now) - now) * t / over
        t -= over
        now = min(to, now)
    return now


def play(job):
    count, style, size, seed = job
    rnd, s = random.Random(seed), STYLES[style]
    spread = size / 2 * 0.9 - 32
    pos = [[rnd.uniform(-spread, spread), rnd.uniform(-spread, spread)] for _ in range(count)]
    ready = [rnd.uniform(*s["prep"]) * 60 for _ in range(count)]
    lull = [0.0] * count                     # 놓친 뒤 숨 고르는 시간
    ring = list(range(count))                # 살아 있는 색 = 그 색의 주인
    team = {c: [c] for c in ring}            # 주인 + 노예
    captures, t, duel = [], 0, None
    while len(ring) > 1 and t < LIMIT:
        t += STEP
        half = border(t, size) / 2 - 8
        for p in pos:                        # 보더에 밀려 안으로
            p[0], p[1] = max(-half, min(half, p[0])), max(-half, min(half, p[1]))
        for i, hunter in enumerate(ring):
            prey = ring[(i + 1) % len(ring)]
            goal = pos[prey]
            near = 0
            for m in team[hunter]:
                if t < ready[m] or t < lull[m]:
                    continue
                dx, dy = goal[0] - pos[m][0], goal[1] - pos[m][1]
                dist = math.hypot(dx, dy)
                if dist > SIGHT:
                    if rnd.random() < s["duty"]:
                        go = min(dist, s["speed"] * STEP)
                        pos[m][0] += dx / dist * go
                        pos[m][1] += dy / dist * go
                    continue
                near += 1.0 if m == hunter else 0.55   # 노예는 체력 6칸, 공격력 0.6배
            if not near:
                continue
            guards = sum(math.hypot(pos[g][0] - goal[0], pos[g][1] - goal[1]) < SIGHT for g in team[prey] if g != prey)
            odds = s["catch"] * near / (near + 0.35 * guards) * min(2.0, 0.6 + 0.4 * near)
            if rnd.random() < min(0.95, odds):
                captures.append((t, hunter, len(ring)))
                team[hunter] += team.pop(prey)
                ring.remove(prey)
                if len(ring) == 2:
                    duel = {c: len(team[c]) for c in ring}
                break                        # 사슬이 바뀌었으니 다음 걸음에서 다시 본다
            for m in team[hunter]:
                lull[m] = t + rnd.uniform(40, 180)
            away = rnd.uniform(80, 350)
            turn = rnd.uniform(0, 2 * math.pi)
            goal[0] += math.cos(turn) * away
            goal[1] += math.sin(turn) * away
        for c in ring:                       # 쫓기지 않아도 조금씩 움직인다
            pos[c][0] += rnd.uniform(-1.5, 1.5) * STEP
            pos[c][1] += rnd.uniform(-1.5, 1.5) * STEP
    return dict(captures=captures, winner=ring[0] if len(ring) == 1 else None, end=t, duel=duel)


def summary(count, style, games):
    done = [g for g in games if g["winner"] is not None]
    ends = sorted(g["end"] / 60 for g in done)
    pick = lambda q: ends[min(len(ends) - 1, int(q * len(ends)))]
    left = lambda g, minute: count - sum(c[0] <= minute * 60 for c in g["captures"])
    first = [g["captures"][0][0] / 60 for g in games if g["captures"]]
    duels = [g for g in done if g["duel"] and len(set(g["duel"].values())) > 1]
    return dict(players=count, style=style, finished=len(done) / len(games),
                first=statistics.median(first), end=[pick(.1), pick(.5), pick(.9)],
                first_wins=sum(g["captures"][0][1] == g["winner"] for g in done) / len(done),
                big_wins=sum(g["duel"][g["winner"]] == max(g["duel"].values()) for g in duels) / max(1, len(duels)),
                curve=[[m, statistics.mean(left(g, m) for g in games)] for m in range(0, 241, 10)])


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("--players", default="4,8,12,16")
    ap.add_argument("--games", type=int, default=300)
    ap.add_argument("--size", type=float, default=SIZE)
    ap.add_argument("--json")
    a = ap.parse_args()
    out = []
    with Pool() as pool:
        for count in map(int, a.players.split(",")):
            for style in STYLES:
                games = pool.map(play, [(count, style, a.size, 1000 * count + i) for i in range(a.games)], chunksize=10)
                r = summary(count, style, games)
                out.append(r)
                at = dict(r["curve"])
                print(f"{count:>2}명 {style}: 첫 사냥 {r['first']:.0f}분, 끝 {r['end'][0]:.0f}~{r['end'][1]:.0f}~{r['end'][2]:.0f}분, "
                      f"남은 색 30분 {at[30]:.1f} / 90분 {at[90]:.1f} / 140분 {at[140]:.1f} / 180분 {at[180]:.1f}, "
                      f"첫 사냥한 팀 우승 {r['first_wins']:.0%}, 마지막 둘 중 큰 팀 우승 {r['big_wins']:.0%}, 끝난 판 {r['finished']:.0%}", flush=True)
    if a.json:
        json.dump(out, open(a.json, "w"), ensure_ascii=False)
