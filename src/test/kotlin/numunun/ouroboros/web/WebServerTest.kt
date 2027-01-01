package numunun.ouroboros.web

import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.io.TempDir
import java.net.Socket
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import java.nio.file.Files
import java.nio.file.Path
import kotlin.io.path.createDirectories
import kotlin.io.path.writeText
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class WebServerTest {

    @TempDir
    lateinit var temp: Path

    private lateinit var server: WebServer
    private val client = HttpClient.newHttpClient()

    @BeforeTest
    fun setUp() {
        val root = temp.resolve("web").createDirectories()
        root.resolve("index.html").writeText("<h1>hi</h1>")
        root.resolve("files/mods").createDirectories().resolve("a.jar").writeText("jar")
        root.resolve(".hidden").writeText("secret")
        temp.resolve("config.yml").writeText("secret")
        Files.createSymbolicLink(root.resolve("link.yml"), temp.resolve("config.yml"))
        server = WebServer(root, 0)
    }

    @AfterEach
    fun tearDown() = server.close()

    private fun request(path: String, method: String = "GET"): HttpResponse<String> = client.send(
        HttpRequest.newBuilder(URI.create("http://127.0.0.1:${server.port}$path"))
            .method(method, HttpRequest.BodyPublishers.noBody()).build(),
        HttpResponse.BodyHandlers.ofString(),
    )

    @Test
    fun `serves the page and files`() {
        assertEquals("<h1>hi</h1>", request("/").body())
        assertEquals("jar", request("/files/mods/a.jar").body())
    }

    @Test
    fun `hides folders, dot files and anything outside the web folder`() {
        listOf("/files/mods", "/files/mods/", "/.hidden", "/link.yml", "/nope", "/%2e%2e/config.yml", "/..%2fconfig.yml", "/files/%2e%2e/%2e%2e/config.yml", "/..%5cconfig.yml")
            .forEach { assertEquals(404, request(it).statusCode(), it) }
    }

    @Test
    fun `a raw dot dot path cannot escape`() {
        Socket("127.0.0.1", server.port).use { socket ->
            socket.getOutputStream().write("GET /../config.yml HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n".toByteArray())
            val answer = socket.getInputStream().readBytes().decodeToString()
            assertTrue(answer.startsWith("HTTP/1.1 404"), answer)
        }
    }

    @Test
    fun `only reading is allowed`() {
        assertEquals(405, request("/", "POST").statusCode())
        val head = request("/", "HEAD")
        assertEquals(200, head.statusCode())
        assertEquals("", head.body())
    }
}
