package numunun.ouroboros.listener

import net.kyori.adventure.text.Component
import numunun.ouroboros.support.TestServices
import numunun.ouroboros.support.testSettings
import org.bukkit.event.EventHandler
import org.bukkit.event.EventPriority
import org.bukkit.event.Listener
import org.bukkit.event.player.PlayerJoinEvent
import org.bukkit.event.player.PlayerQuitEvent
import org.bukkit.plugin.Plugin
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.BeforeEach
import org.mockbukkit.mockbukkit.MockBukkit
import org.mockbukkit.mockbukkit.ServerMock
import kotlin.test.Test
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull

/** During a game nobody may learn who joined or left: together with a target change it reveals the color. */
class JoinQuitMessageTest {

    private lateinit var server: ServerMock
    private lateinit var plugin: Plugin
    private lateinit var services: TestServices
    private var last: Component? = null

    private val spy = object : Listener {
        @EventHandler(priority = EventPriority.MONITOR)
        fun onJoin(event: PlayerJoinEvent) { last = event.joinMessage() }

        @EventHandler(priority = EventPriority.MONITOR)
        fun onQuit(event: PlayerQuitEvent) { last = event.quitMessage() }
    }

    @BeforeEach
    fun setUp() {
        server = MockBukkit.mock()
        server.addSimpleWorld("world")
        plugin = MockBukkit.createMockPlugin()
        val settings = testSettings("start.scatter" to "false")
        services = TestServices(plugin, settings)
        listOf(
            PresenceListener(plugin, services.game, services.roles, services.holds, services.bodies, services.combat, settings),
            RulesListener(services.game, settings),
            spy,
        ).forEach { server.pluginManager.registerEvents(it, plugin) }
    }

    @AfterEach
    fun tearDown() {
        MockBukkit.unmock()
    }

    @Test
    fun `messages are shown outside a game and hidden during one`() {
        val players = List(3) { server.addPlayer() }
        assertNotNull(last, "the lobby still says who joined")

        services.game.start(players)
        players[0].disconnect()
        assertNull(last)
        last = Component.text("?")
        players[0].reconnect()
        assertNull(last)

        services.game.stop()
        players[0].disconnect()
        assertNotNull(last)
    }

    @Test
    fun `the quit that ends the game is hidden too`() {
        val players = List(2) { server.addPlayer() }
        services.game.start(players)
        services.combat.recordHit(players[0].uniqueId, players[1].uniqueId, System.currentTimeMillis())

        players[1].disconnect()

        assertFalse(services.game.isRunning)
        assertNull(last)
    }
}
