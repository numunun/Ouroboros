package numunun.ouroboros.feature

import numunun.ouroboros.config.Keys
import numunun.ouroboros.config.SettingValues
import numunun.ouroboros.core.GameSession
import numunun.ouroboros.game.GameLifecycleListener
import numunun.ouroboros.game.GameService
import numunun.ouroboros.game.RespawnHoldService
import numunun.ouroboros.ui.Messages
import org.bukkit.Bukkit
import org.bukkit.Material
import org.bukkit.Sound
import org.bukkit.entity.Player
import org.bukkit.inventory.ItemStack
import org.bukkit.plugin.Plugin
import org.bukkit.scheduler.BukkitTask
import java.util.UUID

/**
 * 쫓던 주인이 나가서 돌아오지 않으면 그 주인에게 쓴 추적기 아이템의 일부를 돌려준다.
 *
 * - 몸이 남아 있는 동안은 아직 잡을 수 있으므로 나간 것으로 세지 않는다.
 * - 잡았거나 넘겨받았으면 그 팀을 얻었으므로 돌려주지 않는다.
 * - 받을 사람이 없거나 죽었거나 부활 유예 중이면 받을 수 있을 때 준다.
 */
class TrackerRefund(
    private val plugin: Plugin,
    private val game: GameService,
    private val holds: RespawnHoldService,
    private val settings: SettingValues,
) : GameLifecycleListener {

    /** 목표였던 주인 → 사용자 → 쓴 아이템 */
    private val spent = HashMap<UUID, HashMap<UUID, MutableList<Material>>>()

    /** 목표였던 주인 → 나가 있은 시간(초) */
    private val absent = HashMap<UUID, Int>()

    /** 사용자 → 아직 못 준 아이템 */
    private val owed = HashMap<UUID, MutableList<Material>>()
    private var ticker: BukkitTask? = null

    fun record(user: UUID, target: UUID, item: Material) {
        spent.getOrPut(target) { HashMap() }.getOrPut(user) { ArrayList() } += item
    }

    override fun onGameStart(session: GameSession) {
        ticker = Bukkit.getScheduler().runTaskTimer(plugin, Runnable { tick() }, 20L, 20L)
    }

    /** 잡히거나 넘어가서 더는 주인이 아닌 사람의 기록을 지운다. */
    override fun onSessionChanged(session: GameSession) {
        spent.keys.removeIf { id -> session.colorOf(id)?.let { session.team(it)?.ownerId } != id }
        absent.keys.retainAll(spent.keys)
    }

    override fun onGameEnd() {
        ticker?.cancel()
        ticker = null
        spent.clear()
        absent.clear()
        owed.clear()
    }

    private fun tick() {
        val percent = settings[Keys.TRACKER_REFUND_PERCENT]
        spent.keys.toList().forEach { target ->
            if (Bukkit.getPlayer(target) != null || game.hasBody(target)) {
                absent.remove(target)
                return@forEach
            }
            val seconds = absent.merge(target, 1, Int::plus)!!
            if (seconds < settings[Keys.TRACKER_REFUND_AFTER]) return@forEach

            absent.remove(target)
            spent.remove(target)?.forEach { (user, items) ->
                val count = (items.size * percent + 50) / 100 // 반올림
                if (count > 0) owed.getOrPut(user) { ArrayList() } += items.takeLast(count)
            }
        }
        owed.keys.toList().forEach { id ->
            val player = Bukkit.getPlayer(id) ?: return@forEach
            if (!player.isDead && !holds.isPendingOrHeld(id)) owed.remove(id)?.let { give(player, it) }
        }
    }

    private fun give(player: Player, items: List<Material>) {
        val stacks = items.groupingBy { it }.eachCount().map { (type, count) -> ItemStack(type, count) }
        player.inventory.addItem(*stacks.toTypedArray()).values // 가방이 꽉 찼으면 발밑에
            .forEach { player.world.dropItem(player.location, it) }
        player.sendMessage(Messages.trackerRefunded(items.size))
        player.playSound(player.location, Sound.ENTITY_ITEM_PICKUP, 0.8f, 1.0f)
    }
}
