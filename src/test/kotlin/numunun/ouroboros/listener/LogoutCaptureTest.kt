package numunun.ouroboros.listener

import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer
import numunun.ouroboros.core.Role
import numunun.ouroboros.game.EndReason
import numunun.ouroboros.support.TestServices
import numunun.ouroboros.support.testSettings
import org.bukkit.plugin.Plugin
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.BeforeEach
import org.mockbukkit.mockbukkit.MockBukkit
import org.mockbukkit.mockbukkit.ServerMock
import org.mockbukkit.mockbukkit.entity.PlayerMock
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/** Logging out right after being hit by the hunter must not save the owner. */
class LogoutCaptureTest {

    private lateinit var server: ServerMock
    private lateinit var plugin: Plugin
    private lateinit var services: TestServices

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

    private fun startGame(players: Int = 4, vararg overrides: Pair<String, String>) {
        val settings = testSettings("start.scatter" to "false", *overrides)
        services = TestServices(plugin, settings)
        server.pluginManager.registerEvents(
            PresenceListener(plugin, services.game, services.roles, services.holds, services.bodies, services.combat, settings),
            plugin,
        )
        server.pluginManager.registerEvents(services.holds, plugin)
        services.game.start(List(players) { server.addPlayer() })
        // Everyone is out of alarm range of each other, so nobody leaves a body behind.
        server.onlinePlayers.forEachIndexed { i, player -> player.teleport(player.location.add(i * 100.0, 0.0, 0.0)) }
    }

    private val session get() = services.game.session!!

    private fun ownerOf(index: Int): PlayerMock =
        server.getPlayer(session.team(session.aliveColors[index])!!.ownerId) as PlayerMock

    private fun hit(attacker: PlayerMock, victim: PlayerMock, secondsAgo: Int = 1) =
        services.combat.recordHit(attacker.uniqueId, victim.uniqueId, System.currentTimeMillis() - secondsAgo * 1000L)

    private fun PlayerMock.allMessages(): List<String> =
        generateSequence { nextComponentMessage() }
            .map { PlainTextComponentSerializer.plainText().serialize(it) }
            .toList()

    @Test
    fun `an owner who quits right after being hit is captured with the whole team`() {
        startGame()
        val hunter = ownerOf(0)
        val prey = ownerOf(1)
        val slave = ownerOf(2)
        val next = session.aliveColors[3]
        services.game.capture(session.aliveColors[1], session.aliveColors[2])
        val hunterColor = session.colorOf(hunter.uniqueId)!!
        hunter.allMessages()

        hit(hunter, prey)
        prey.disconnect()

        assertEquals(Role.SLAVE, session.roleOf(prey.uniqueId))
        assertEquals(hunterColor, session.colorOf(prey.uniqueId))
        assertEquals(hunterColor, session.colorOf(slave.uniqueId))
        assertEquals(next, session.targetOf(hunterColor))
        assertTrue(hunter.allMessages().any { "사냥 성공" in it })

        prey.allMessages()
        prey.reconnect()
        assertEquals(Role.SLAVE, session.roleOf(prey.uniqueId))
        assertTrue(services.roles.isMarked(prey))
        assertTrue(prey.allMessages().any { "맞은 직후 나가서" in it }, "the captured player must learn why")

        prey.disconnect()
        prey.reconnect()
        assertFalse(prey.allMessages().any { "맞은 직후 나가서" in it }, "the reason is shown only once")
    }

    @Test
    fun `a hit by the hunter's slave counts too`() {
        startGame()
        val slave = ownerOf(1)
        val prey = ownerOf(2)
        services.game.capture(session.aliveColors[0], session.aliveColors[1])

        hit(slave, prey)
        prey.disconnect()

        assertEquals(session.colorOf(slave.uniqueId), session.colorOf(prey.uniqueId))
    }

    @Test
    fun `quitting long after the last hit only makes the team dormant`() {
        startGame()
        val prey = ownerOf(1)
        val color = session.colorOf(prey.uniqueId)!!

        hit(ownerOf(0), prey, secondsAgo = 11)
        prey.disconnect()

        assertEquals(Role.OWNER, session.roleOf(prey.uniqueId))
        assertTrue(session.isDormant(color))
    }

    @Test
    fun `zero turns the rule off`() {
        startGame(4, "combat.logout-capture-seconds" to "0")
        val prey = ownerOf(1)

        hit(ownerOf(0), prey)
        prey.disconnect()

        assertEquals(Role.OWNER, session.roleOf(prey.uniqueId))
    }

    @Test
    fun `being kicked is not running away`() {
        startGame()
        val prey = ownerOf(1)

        hit(ownerOf(0), prey)
        prey.kick()

        assertFalse(prey.isOnline)
        assertEquals(Role.OWNER, session.roleOf(prey.uniqueId))
    }

    @Test
    fun `a slave quitting after a hit changes nothing`() {
        startGame()
        val hunter = ownerOf(0)
        val slave = ownerOf(2)
        services.game.capture(session.aliveColors[1], session.aliveColors[2])
        val before = session.aliveColors
        val color = session.colorOf(slave.uniqueId)

        hit(hunter, slave)
        slave.disconnect()

        assertEquals(before, session.aliveColors)
        assertEquals(color, session.colorOf(slave.uniqueId))
    }

    @Test
    fun `a hit from someone who is no longer the hunter does not count`() {
        startGame()
        val hunter = ownerOf(0)
        val prey = ownerOf(1)

        hit(hunter, prey)
        hunter.disconnect() // now dormant, cannot hunt
        prey.disconnect()

        assertEquals(Role.OWNER, session.roleOf(prey.uniqueId))
    }

    @Test
    fun `in the final duel it ends the game`() {
        startGame(2)
        val prey = ownerOf(1)

        hit(ownerOf(0), prey)
        prey.disconnect()

        assertFalse(services.game.isRunning)
        assertEquals(EndReason.VICTORY, services.game.lastEndReason)
        prey.reconnect()
        assertFalse(services.roles.isMarked(prey))
    }
}
