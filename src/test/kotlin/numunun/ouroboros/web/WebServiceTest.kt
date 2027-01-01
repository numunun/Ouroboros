package numunun.ouroboros.web

import numunun.ouroboros.support.MapConfigSource
import numunun.ouroboros.support.TestServices
import numunun.ouroboros.support.testSettings
import org.bukkit.plugin.Plugin
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.BeforeEach
import org.mockbukkit.mockbukkit.MockBukkit
import org.mockbukkit.mockbukkit.ServerMock
import java.net.ConnectException
import java.net.HttpURLConnection
import java.net.ServerSocket
import java.net.URI
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class WebServiceTest {

    private lateinit var server: ServerMock
    private lateinit var plugin: Plugin

    @BeforeEach
    fun setUp() {
        server = MockBukkit.mock()
        server.addSimpleWorld("world")
        plugin = MockBukkit.createMockPlugin()
    }

    @AfterEach
    fun tearDown() = MockBukkit.unmock()

    private fun freePort(): Int = ServerSocket(0).use { it.localPort }

    private fun code(port: Int, path: String): Int =
        (URI("http://127.0.0.1:$port$path").toURL().openConnection() as HttpURLConnection).responseCode

    @Test
    fun `a running game is not visible from the web`() {
        val port = freePort()
        val settings = testSettings("start.scatter" to "false", "web.enabled" to "true", "web.port" to "$port")
        WebService(plugin, settings).use { web ->
            web.apply()
            val services = TestServices(plugin, settings)
            services.game.start(List(3) { server.addPlayer() })
            services.saves.save()
            listOf("/status.json", "/session.yml", "/../session.yml", "/%2e%2e/session.yml", "/%2e%2e/config.yml")
                .forEach { assertEquals(404, code(port, it), it) }
        }
    }

    @Test
    fun `it is off by default and turning the setting off closes the port`() {
        val port = freePort()
        val settings = testSettings("web.port" to "$port")
        WebService(plugin, settings).use { web ->
            web.apply()
            assertFailsWith<ConnectException> { code(port, "/") }

            settings.setFromInput(MapConfigSource(), "web.enabled", "true").getOrThrow()
            assertEquals(404, code(port, "/"))

            settings.setFromInput(MapConfigSource(), "web.enabled", "false").getOrThrow()
            assertFailsWith<ConnectException> { code(port, "/") }
        }
    }
}
