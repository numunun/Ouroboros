package numunun.ouroboros.listener

import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer
import numunun.ouroboros.core.Role
import numunun.ouroboros.support.TestServices
import numunun.ouroboros.support.testSettings
import org.bukkit.Material
import org.bukkit.damage.DamageSource
import org.bukkit.damage.DamageType
import org.bukkit.entity.Entity
import org.bukkit.entity.LivingEntity
import org.bukkit.entity.Mannequin
import org.bukkit.event.entity.EntityDamageByEntityEvent
import org.bukkit.event.entity.EntityDamageEvent
import org.bukkit.event.entity.EntityDeathEvent
import org.bukkit.inventory.ItemStack
import org.bukkit.plugin.Plugin
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.BeforeEach
import org.mockbukkit.mockbukkit.MockBukkit
import org.mockbukkit.mockbukkit.ServerMock
import org.mockbukkit.mockbukkit.entity.PlayerMock
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** An owner who quits while the hunter is near leaves a body that can still be hunted. */
class LogoutBodyTest {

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

    /** Players stand next to each other unless moved. */
    private fun startGame(players: Int = 4, vararg overrides: Pair<String, String>) {
        val settings = testSettings("start.scatter" to "false", *overrides)
        services = TestServices(plugin, settings)
        listOf(
            PresenceListener(plugin, services.game, services.roles, services.holds, services.bodies, services.combat, settings),
            services.holds,
            services.bodies,
        ).forEach { server.pluginManager.registerEvents(it, plugin) }
        services.game.start(List(players) { server.addPlayer() })
    }

    private val session get() = services.game.session!!

    private fun ownerOf(index: Int): PlayerMock =
        server.getPlayer(session.team(session.aliveColors[index])!!.ownerId) as PlayerMock

    private fun bodyOf(player: PlayerMock): LivingEntity? = services.bodies.entityOf(player.uniqueId)

    private fun bodiesInWorld(): Int = server.worlds.sumOf { it.getEntitiesByClass(Mannequin::class.java).size }

    private fun passSeconds(seconds: Int) = server.scheduler.performTicks(seconds * 20L)

    private fun sourceOf(attacker: Entity?): DamageSource =
        if (attacker == null) DamageSource.builder(DamageType.LAVA).build()
        else DamageSource.builder(DamageType.PLAYER_ATTACK).withCausingEntity(attacker).withDirectEntity(attacker).build()

    /** @return true if the damage went through */
    private fun damage(body: LivingEntity, attacker: PlayerMock?): Boolean {
        val source = sourceOf(attacker)
        val event =
            if (attacker == null) EntityDamageEvent(body, EntityDamageEvent.DamageCause.LAVA, source, 4.0)
            else EntityDamageByEntityEvent(attacker, body, EntityDamageEvent.DamageCause.ENTITY_ATTACK, source, 4.0)
        server.pluginManager.callEvent(event)
        return !event.isCancelled
    }

    private fun kill(body: LivingEntity, attacker: PlayerMock): EntityDeathEvent =
        EntityDeathEvent(body, sourceOf(attacker), mutableListOf(ItemStack(Material.DIAMOND_HELMET)), 5)
            .also { server.pluginManager.callEvent(it) }

    private fun PlayerMock.allMessages(): List<String> =
        generateSequence { nextComponentMessage() }
            .map { PlainTextComponentSerializer.plainText().serialize(it) }
            .toList()

    @Test
    fun `the body stays as the target with the owner's health and armor`() {
        startGame()
        val hunter = ownerOf(0)
        val prey = ownerOf(1)
        val preyColor = session.colorOf(prey.uniqueId)!!
        prey.health = 7.0
        prey.inventory.setHelmet(ItemStack(Material.IRON_HELMET))
        hunter.allMessages()

        prey.disconnect()

        val body = assertNotNull(bodyOf(prey))
        assertEquals(7.0, body.health)
        assertEquals(Material.IRON_HELMET, body.equipment!!.helmet.type)
        assertFalse(session.isDormant(preyColor))
        assertEquals(preyColor, session.targetOf(session.colorOf(hunter.uniqueId)!!))
        assertTrue(hunter.allMessages().any { "30초 동안" in it }, "the hunter must be told")
    }

    @Test
    fun `only the hunter team can hurt the body`() {
        startGame()
        val prey = ownerOf(1)
        prey.disconnect()
        val body = bodyOf(prey)!!

        assertTrue(damage(body, ownerOf(0)))
        assertFalse(damage(body, ownerOf(3)), "an unrelated team")
        assertFalse(damage(body, ownerOf(2)), "the prey's own target")
        assertFalse(damage(body, null), "lava")
    }

    @Test
    fun `killing the body captures the whole team`() {
        startGame()
        val hunter = ownerOf(0)
        val prey = ownerOf(1)
        val slave = ownerOf(2)
        services.game.capture(session.aliveColors[1], session.aliveColors[2])
        val hunterColor = session.colorOf(hunter.uniqueId)
        prey.disconnect()

        val death = kill(bodyOf(prey)!!, hunter)

        assertTrue(death.drops.isEmpty(), "the copied armor must not drop")
        assertEquals(0, death.droppedExp)
        assertNull(bodyOf(prey))
        assertEquals(hunterColor, session.colorOf(prey.uniqueId))
        assertEquals(hunterColor, session.colorOf(slave.uniqueId))

        prey.allMessages()
        prey.reconnect()
        assertEquals(Role.SLAVE, session.roleOf(prey.uniqueId))
        assertTrue(prey.allMessages().any { "남은 몸이 헌터에게 잡혔습니다" in it })
    }

    @Test
    fun `the body disappears after the time and the team goes dormant`() {
        startGame()
        val prey = ownerOf(1)
        val preyColor = session.colorOf(prey.uniqueId)!!
        val nextColor = session.targetOf(preyColor)
        prey.disconnect()

        passSeconds(28)
        assertNotNull(bodyOf(prey))
        passSeconds(3)

        assertNull(bodyOf(prey))
        assertEquals(0, bodiesInWorld())
        assertTrue(session.isDormant(preyColor))
        assertEquals(nextColor, session.targetOf(session.aliveColors[0]))
        assertEquals(Role.OWNER, session.roleOf(prey.uniqueId))
    }

    @Test
    fun `coming back in time continues from the body without protection`() {
        startGame()
        val prey = ownerOf(1)
        prey.disconnect()
        val body = bodyOf(prey)!!
        body.health = 3.0
        val moved = body.location.add(5.0, 0.0, 0.0)
        body.teleport(moved)

        prey.reconnect()

        assertEquals(3.0, prey.health)
        assertEquals(moved.x, prey.location.x)
        assertFalse(services.holds.isPendingOrHeld(prey.uniqueId), "no rejoin hold, otherwise quitting would still save the owner")
        assertEquals(0, bodiesInWorld())
        assertFalse(session.isDormant(session.colorOf(prey.uniqueId)!!))
    }

    @Test
    fun `quitting again after the body was hit counts as being caught`() {
        startGame()
        val hunter = ownerOf(0)
        val prey = ownerOf(1)
        prey.disconnect()
        damage(bodyOf(prey)!!, hunter)
        prey.reconnect()

        prey.disconnect()

        assertEquals(session.colorOf(hunter.uniqueId), session.colorOf(prey.uniqueId))
        assertEquals(0, bodiesInWorld())
    }

    @Test
    fun `coming back late gets the usual hold`() {
        startGame()
        val prey = ownerOf(1)
        prey.disconnect()
        passSeconds(31)

        prey.reconnect()

        assertTrue(services.holds.isHeld(prey.uniqueId))
    }

    @Test
    fun `no body when the hunter is far or when kicked`() {
        startGame()
        val far = ownerOf(1)
        ownerOf(0).teleport(ownerOf(0).location.add(41.0, 0.0, 0.0))
        far.disconnect()
        assertNull(bodyOf(far))
        assertTrue(session.isDormant(session.colorOf(far.uniqueId)!!))

        val kicked = ownerOf(3) // hunted by ownerOf(2), right next to it
        kicked.kick()
        assertNull(bodyOf(kicked))
    }

    @Test
    fun `slaves leave nothing behind`() {
        startGame()
        val slave = ownerOf(2)
        services.game.capture(session.aliveColors[1], session.aliveColors[2])
        slave.disconnect()
        assertEquals(0, bodiesInWorld())
    }

    @Test
    fun `zero turns it off`() {
        startGame(4, "presence.body-seconds" to "0")
        val prey = ownerOf(1)
        prey.disconnect()
        assertEquals(0, bodiesInWorld())
        assertTrue(session.isDormant(session.colorOf(prey.uniqueId)!!))
    }

    @Test
    fun `ending the game removes the bodies`() {
        startGame()
        ownerOf(1).disconnect()
        assertEquals(1, bodiesInWorld())
        services.game.stop()
        assertEquals(0, bodiesInWorld())
    }

    @Test
    fun `killing the body in the final duel wins the game`() {
        startGame(2)
        val hunter = ownerOf(0)
        val prey = ownerOf(1)
        prey.disconnect()
        kill(bodyOf(prey)!!, hunter)
        assertFalse(services.game.isRunning)
    }
}
