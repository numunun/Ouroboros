import java.nio.file.Path;

/** 시험용: 플러그인 안의 웹서버만 따로 켠다. java -cp <플러그인 jar> scripts/Serve.java <웹 폴더> <포트> */
public class Serve {
    public static void main(String[] args) throws Exception {
        var server = new numunun.ouroboros.web.WebServer(Path.of(args[0]), Integer.parseInt(args[1]));
        System.out.println("http://127.0.0.1:" + server.getPort() + "/");
        Thread.sleep(Long.MAX_VALUE);
    }
}
