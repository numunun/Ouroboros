import java.io.*;
import java.net.ServerSocket;
import java.nio.file.*;
import java.util.Properties;

/** 시험용 가짜 Paper. 진짜 서버처럼 콘솔에 찍고 명령을 받는다. 마인크래프트 코드는 없다. (test_host.py) */
public class FakePaper {
    static void log(String level, String text) {
        System.out.println("[" + java.time.LocalTime.now().withNano(0) + " " + level + "]: " + text);
    }

    public static void main(String[] args) throws Exception {
        if (!Files.readString(Path.of("eula.txt")).contains("eula=true")) return;
        var settings = new Properties();
        try (var in = new FileReader("server.properties")) { settings.load(in); }
        Files.createDirectories(Path.of("world/region"));
        Files.writeString(Path.of("world/region/r.0.0.mca"), "월드");
        Files.writeString(Path.of("world/session.lock"), "");
        Path save = Path.of("plugins/Ouroboros/session.yml");
        boolean inGame = false;
        int players = 0;
        log("INFO", "Starting minecraft server version 26.4.1");
        try (var port = new ServerSocket(Integer.parseInt(settings.getProperty("server-port")))) {
            Thread.sleep(1200);
            log("INFO", "Done (1.200s)! For help, type \"help\"");
            var in = new BufferedReader(new InputStreamReader(System.in));
            for (String line; (line = in.readLine()) != null; ) {
                String[] w = line.split(" ", 3);
                switch (w[0]) {
                    case "join" -> { players++; log("INFO", w[1] + "[/192.168.0.9:50000] logged in with entity id 1 at ([world]0.5, 64.0, 0.5)"); }
                    case "knock" -> log("INFO", w[1] + " (/192.168.0.9:50001) lost connection: You are not white-listed on this server!");
                    case "whitelist" -> log("INFO", "System chat: Added " + w[2] + " to the whitelist");
                    case "save-all" -> log("INFO", "Saved the game");
                    case "echo" -> log("INFO", line.substring(5));
                    case "crash" -> Runtime.getRuntime().halt(1);
                    case "catch" -> {
                        log("INFO", "[Ouroboros] [death] " + w[1] + "(GOLD) ← " + w[2] + "(RED) 직접 : CAPTURE");
                        log("WARN", w[1] + " moved too quickly! 1.0,2.0,3.0");
                        log("WARN", "Can't keep up!");
                    }
                    case "ouro" -> {
                        switch (w[1]) {
                            case "start" -> {
                                if (players < 2) { log("INFO", "[꼬리잡기] 최소 2명이 필요합니다. (현재 " + players + "명)"); break; }
                                log("INFO", "[꼬리잡기] 먹이사슬: 빨강 ▶ 주황 ↻");
                                Files.writeString(save, "판");
                                inGame = true;
                                log("INFO", "[Ouroboros] 게임 시작: " + players + "명");
                            }
                            case "resume" -> {
                                log("INFO", "[꼬리잡기] 먹이사슬: 빨강 ▶ 노랑 ↻");
                                inGame = true;
                                log("INFO", "[Ouroboros] 게임 이어하기: 2색 생존");
                            }
                            case "stop" -> { inGame = false; log("INFO", "[Ouroboros] 게임 종료"); }
                        }
                    }
                    case "stop" -> {
                        Files.writeString(Path.of("stopped.txt"), inGame ? "게임 저장" : "그냥");
                        return;
                    }
                }
            }
        }
    }
}
