package numunun.ouroboros.web

import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import java.io.IOException
import java.net.InetSocketAddress
import java.nio.file.Files
import java.nio.file.InvalidPathException
import java.nio.file.Path
import java.util.Locale
import java.util.concurrent.ExecutorService
import java.util.concurrent.Executors

/**
 * 웹사이트와 런처 파일을 내보내는 작은 웹서버. Bukkit 도 게임도 모른다.
 *
 * 인터넷에 열리는 포트라서 할 수 있는 일을 좁혀 둔다.
 * - GET 과 HEAD 만 받는다.
 * - [root] 안의 파일만 준다. 폴더 목록, 점으로 시작하는 이름, 밖을 가리키는 링크는 모두 404.
 */
class WebServer(
    private val root: Path,
    port: Int,
) : AutoCloseable {

    private val executor: ExecutorService = Executors.newVirtualThreadPerTaskExecutor()
    private val server: HttpServer

    /** 실제로 열린 포트 */
    val port: Int get() = server.address.port

    init {
        // 요청을 일부러 천천히 보내 연결을 붙잡아 두는 것을 막는다. 이미 정해 둔 값이 있으면 따른다.
        LIMITS.forEach { (key, value) -> if (System.getProperty(key) == null) System.setProperty(key, value) }
        server = try {
            HttpServer.create(InetSocketAddress(port), 0)
        } catch (e: IOException) {
            executor.close()
            throw e
        }
        server.executor = executor
        server.createContext("/") { exchange -> exchange.use { handle(it) } }
        server.start()
    }

    override fun close() {
        server.stop(0)
        executor.shutdownNow()
    }

    private fun handle(exchange: HttpExchange) {
        exchange.responseHeaders.set("X-Content-Type-Options", "nosniff")
        if (exchange.requestMethod != "GET" && exchange.requestMethod != "HEAD") {
            exchange.responseHeaders.set("Allow", "GET, HEAD")
            return sendText(exchange, 405, "GET only")
        }

        val path = exchange.requestURI.path ?: return sendText(exchange, 404, "Not found")
        val file = resolve(path) ?: return sendText(exchange, 404, "Not found")
        sendFile(exchange, file)
    }

    /** 내보내도 되는 파일이면 그 경로, 아니면 null */
    internal fun resolve(requestPath: String): Path? {
        val relative = if (requestPath == "/") "index.html" else requestPath.removePrefix("/")
        val parts = relative.split('/')
        if (parts.any { it.isEmpty() || it.startsWith(".") || '\\' in it || ':' in it || '\u0000' in it }) return null

        return try {
            val real = root.resolve(relative).toRealPath()
            real.takeIf { it.startsWith(root.toRealPath()) && Files.isRegularFile(it) }
        } catch (_: IOException) {
            null
        } catch (_: InvalidPathException) {
            null
        }
    }

    private fun sendFile(exchange: HttpExchange, file: Path) {
        val extension = file.fileName.toString().substringAfterLast('.', "").lowercase(Locale.ROOT)
        exchange.responseHeaders.set("Content-Type", TYPES[extension] ?: "application/octet-stream")
        // 목록과 페이지는 늘 새로, 그림과 글꼴은 잠깐 저장해 둔다.
        exchange.responseHeaders.set("Cache-Control", if (extension in CACHED) "public, max-age=3600" else "no-cache")

        val size = Files.size(file)
        if (exchange.requestMethod == "HEAD" || size == 0L) {
            if (size > 0) exchange.responseHeaders.set("Content-Length", size.toString())
            return exchange.sendResponseHeaders(200, -1)
        }
        exchange.sendResponseHeaders(200, size)
        Files.copy(file, exchange.responseBody)
    }

    private fun sendText(exchange: HttpExchange, code: Int, text: String) =
        send(exchange, code, "text/plain; charset=utf-8", text.toByteArray())

    private fun send(exchange: HttpExchange, code: Int, type: String, body: ByteArray) {
        exchange.responseHeaders.set("Content-Type", type)
        if (exchange.requestMethod == "HEAD") return exchange.sendResponseHeaders(code, -1)
        exchange.sendResponseHeaders(code, body.size.toLong())
        exchange.responseBody.write(body)
    }

    companion object {
        private val LIMITS = mapOf(
            "sun.net.httpserver.maxReqTime" to "15",
            "jdk.httpserver.maxConnections" to "256",
        )
        private val CACHED = setOf("woff", "woff2", "png", "webp", "ico", "svg")
        private val TYPES = mapOf(
            "html" to "text/html; charset=utf-8",
            "js" to "text/javascript; charset=utf-8",
            "css" to "text/css; charset=utf-8",
            "json" to "application/json; charset=utf-8",
            "sig" to "text/plain; charset=utf-8",
            "svg" to "image/svg+xml",
            "png" to "image/png",
            "webp" to "image/webp",
            "ico" to "image/x-icon",
            "woff" to "font/woff",
            "woff2" to "font/woff2",
            "zip" to "application/zip",
            "dmg" to "application/x-apple-diskimage",
            "jar" to "application/java-archive",
        )
    }
}
