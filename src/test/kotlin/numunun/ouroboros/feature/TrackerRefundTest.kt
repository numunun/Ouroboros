package numunun.ouroboros.feature

import numunun.ouroboros.listener.PresenceListener
import numunun.ouroboros.support.TestServices
import numunun.ouroboros.support.testSettings
import org.bukkit.Location
import org.bukkit.Material
import org.bukkit.block.BlockFace
import org.bukkit.event.block.Action
import org.bukkit.event.player.PlayerInteractEvent
import org.bukkit.inventory.EquipmentSlot
import org.bukkit.inventory.ItemStack
import org.bukkit.plugin.Plugin
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.BeforeEach
import org.mockbukkit.mockbukkit.MockBukkit
import org.mockbukkit.mockbukkit.ServerMock
import org.mockbukkit.mockbukkit.entity.PlayerMock
import kotlin.test.Test
import kotlin.test.assertEquals

/** Items spent on a target who quits for good come back in part, but never on top of a capture. */
class TrackerRefundTest {

    private lateinit var server: ServerMock
    private lateinit var plugin: Plugin
    private lateinit var services: TestServices
    private lateinit var hunter: PlayerMock
    private lateinit var prey: PlayerMock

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

    /** Everyone stands far apart, so nobody leaves a body unless moved. */
    private fun start(vararg overrides: Pair<String, String>) {
        val settings = testSettings("start.scatter" to "false", "save.auto-save-minutes" to "0", *overrides)
        services = TestServices(plugin, settings)
        val refund = TrackerRefund(plugin, services.game, services.holds, settings).also { services.game.registerHook(it) }
        val tracker = TrackerService(plugin, services.game, services.holds, services.bodies, services.shrink, refund, settings)
            .also { services.game.registerHook(it) }
        listOf(
            PresenceListener(plugin, services.game, services.roles, services.holds, services.bodies, services.combat, settings),
            services.holds, services.bodies, tracker,
        ).forEach { server.pluginManager.registerEvents(it, plugin) }

        val players = List(4) { i ->
            server.addPlayer().also { it.teleport(Location(server.getWorld("world"), i * 500.0, 5.0, 0.0)) }
        }
        services.game.start(players)
        val session = services.game.session!!
        val color = session.aliveColors[0]
        hunter = owner(session.team(color)!!.ownerId)
        prey = owner(session.team(session.targetOf(color)!!)!!.ownerId)
    }

    private fun owner(id: java.util.UUID) = server.getPlayer(id) as PlayerMock

    private fun use(times: Int) {
        hunter.inventory.setItemInMainHand(ItemStack(Material.DIAMOND, times))
        repeat(times) {
            val item = hunter.inventory.itemInMainHand
            server.pluginManager.callEvent(
                PlayerInteractEvent(hunter, Action.RIGHT_CLICK_AIR, item, null, BlockFace.SELF, EquipmentSlot.HAND)
            )
        }
        assertEquals(0, diamonds(), "all spent")
    }

    private fun diamonds() = hunter.inventory.contents.filterNotNull().filter { it.type == Material.DIAMOND }.sumOf { it.amount }

    private fun seconds(n: Int) = server.scheduler.performTicks(20L * n)

    /** Default 33%, rounded to the nearest. */
    @Test
    fun `a third comes back once the target stays away`() {
        start()
        mapOf(1 to 0, 2 to 1, 4 to 1, 5 to 2, 7 to 2, 8 to 3).forEach { (used, returned) ->
            hunter.inventory.clear()
            use(used)
            prey.disconnect()
            seconds(58)
            assertEquals(0, diamonds(), "may still return")
            seconds(4)
            assertEquals(returned, diamonds(), "used $used")
            seconds(100)
            assertEquals(returned, diamonds(), "only once")
            prey.reconnect()
            seconds(1)
        }
    }

    @Test
    fun `nothing comes back if the target returns in time`() {
        start()
        use(2)
        prey.disconnect()
        seconds(40)
        prey.reconnect()
        seconds(40)
        prey.disconnect()
        seconds(40)
        assertEquals(0, diamonds(), "the wait starts over")
    }

    @Test
    fun `a capture is the reward, not a refund`() {
        start()
        use(2)
        services.combat.recordHit(hunter.uniqueId, prey.uniqueId, System.currentTimeMillis())
        prey.disconnect()
        seconds(100)
        assertEquals(0, diamonds())
    }

    @Test
    fun `the wait starts after the body is gone`() {
        start()
        use(2)
        prey.teleport(hunter.location)
        prey.disconnect()
        seconds(80)
        assertEquals(0, diamonds(), "the body could be hunted for 30 of those seconds")
        seconds(14)
        assertEquals(1, diamonds())
    }

    @Test
    fun `a user who is away gets it on return`() {
        start("respawn.rejoin-penalty-seconds" to "5")
        use(2)
        prey.disconnect()
        hunter.disconnect()
        seconds(70)
        hunter.reconnect()
        seconds(2)
        assertEquals(0, diamonds(), "still held")
        seconds(6)
        assertEquals(1, diamonds())
    }

    @Test
    fun `zero percent turns it off`() {
        start("tracker.refund-percent" to "0")
        use(3)
        prey.disconnect()
        seconds(100)
        assertEquals(0, diamonds())
    }
}
