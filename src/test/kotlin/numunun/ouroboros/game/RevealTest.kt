package numunun.ouroboros.game

import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer
import numunun.ouroboros.config.SettingValues
import numunun.ouroboros.feature.TrackerRefund
import numunun.ouroboros.feature.TrackerService
import numunun.ouroboros.support.TestServices
import numunun.ouroboros.support.testSettings
import org.bukkit.Location
import org.bukkit.Particle
import org.bukkit.plugin.Plugin
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.BeforeEach
import org.mockbukkit.mockbukkit.MockBukkit
import org.mockbukkit.mockbukkit.ServerMock
import org.mockbukkit.mockbukkit.entity.PlayerMock
import java.util.UUID
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** After the last shrink two owners could hide from each other forever, so their targets are revealed. */
class RevealTest {

    private class Watcher(server: ServerMock, name: String) : PlayerMock(server, name, UUID.randomUUID()) {
        var particles = 0

        override fun spawnParticle(
            particle: Particle, location: Location, count: Int,
            offsetX: Double, offsetY: Double, offsetZ: Double, extra: Double,
        ) {
            particles++
        }
    }

    private lateinit var server: ServerMock
    private lateinit var plugin: Plugin

    @BeforeEach
    fun setUp() {
        server = MockBukkit.mock()
        server.addSimpleWorld("world")
        plugin = MockBukkit.createMockPlugin()
    }

    @AfterEach
    fun tearDown() {
        MockBukkit.unmock()
    }

    private fun settings(minutes: Int) = testSettings(
        "start.scatter" to "false",
        "border.size" to "400",
        "save.auto-save-minutes" to "0",
        "border.shrink.reveal-minutes" to "$minutes",
        phases = listOf(mapOf("wait" to 1, "to" to 100, "over" to 2)),
    )

    private fun services(settings: SettingValues) = TestServices(plugin, settings).also {
        val refund = TrackerRefund(plugin, it.game, it.holds, settings)
        it.game.registerHook(TrackerService(plugin, it.game, it.holds, it.bodies, it.shrink, refund, settings))
    }

    private fun watchers() = listOf("A", "B").mapIndexed { i, name ->
        Watcher(server, name).also {
            server.addPlayer(it)
            it.teleport(Location(server.getWorld("world"), i * 30.0, 5.0, 0.0))
        }
    }

    private fun seconds(n: Int) = server.scheduler.performTicks(20L * n)

    private fun PlayerMock.reveals(): Int = generateSequence { nextComponentMessage() }
        .count { "목표의 위치가 계속 보입니다" in PlainTextComponentSerializer.plainText().serialize(it) }

    @Test
    fun `everyone is pointed at their target once the time is up`() {
        val services = services(settings(1))
        val players = watchers()
        services.game.start(players)

        seconds(2)
        assertNull(services.shrink.secondsUntilReveal, "still shrinking")
        seconds(1 + 50)
        assertEquals(10, services.shrink.secondsUntilReveal)
        assertEquals(0, players.sumOf { it.particles })
        assertEquals(0, players[0].reveals())

        seconds(15)
        assertTrue(services.shrink.isRevealing)
        players.forEach {
            assertTrue(it.particles > 0, "${it.name} sees the trail without using an item")
            assertEquals(1, it.reveals(), "announced once")
        }

        services.game.stop()
        val before = players.sumOf { it.particles }
        seconds(3)
        assertEquals(before, players.sumOf { it.particles }, "stops with the game")
    }

    @Test
    fun `zero minutes turns it off`() {
        val services = services(settings(0))
        val players = watchers()
        services.game.start(players)
        seconds(600)
        assertNull(services.shrink.secondsUntilReveal)
        assertFalse(services.shrink.isRevealing)
        assertEquals(0, players.sumOf { it.particles })
    }

    @Test
    fun `the countdown survives a restart`() {
        val settings = settings(1)
        val first = services(settings)
        first.game.start(watchers())
        seconds(3 + 40)
        first.saves.suspend()

        val second = services(settings)
        assertNull(second.saves.resume())
        assertEquals(20, second.shrink.secondsUntilReveal)
        seconds(21)
        assertTrue(second.shrink.isRevealing)
    }
}
