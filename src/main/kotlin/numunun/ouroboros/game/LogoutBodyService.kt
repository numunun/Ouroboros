package numunun.ouroboros.game

import io.papermc.paper.datacomponent.item.ResolvableProfile
import io.papermc.paper.event.entity.EntityKnockbackEvent
import numunun.ouroboros.config.Keys
import numunun.ouroboros.config.SettingValues
import numunun.ouroboros.core.ChainColor
import numunun.ouroboros.core.CombatLog
import numunun.ouroboros.core.DeathVerdict
import numunun.ouroboros.core.GameSession
import numunun.ouroboros.core.Relation
import numunun.ouroboros.ui.Messages
import org.bukkit.Bukkit
import org.bukkit.attribute.Attribute
import org.bukkit.entity.LivingEntity
import org.bukkit.entity.Mannequin
import org.bukkit.entity.Player
import org.bukkit.event.EventHandler
import org.bukkit.event.EventPriority
import org.bukkit.event.Listener
import org.bukkit.event.entity.EntityDamageEvent
import org.bukkit.event.entity.EntityDeathEvent
import org.bukkit.plugin.Plugin
import org.bukkit.scheduler.BukkitTask
import java.util.UUID

/**
 * 헌터가 가까이 있을 때 나간 주인의 몸.
 *
 * - 경보 거리 안에 헌터가 있을 때 나가면 그 자리에 몸이 남고, 그동안은 휴면이 되지 않는다.
 * - 헌터 팀만 몸을 다치게 할 수 있다. 쓰러뜨리면 주인을 직접 잡은 것과 같다.
 * - 시간이 지나면 몸이 사라지고 그때 휴면이 된다.
 * - 그 전에 돌아오면 몸이 있던 자리와 체력을 그대로 이어받는다. 유예도 무적도 없다.
 */
class LogoutBodyService(
    private val plugin: Plugin,
    private val game: GameService,
    private val holds: RespawnHoldService,
    private val combat: CombatLog,
    private val settings: SettingValues,
) : Listener, GameLifecycleListener {

    private class Body(val entity: Mannequin, var remaining: Int)

    /** 주인 → 남은 몸 */
    private val bodies = HashMap<UUID, Body>()
    private var ticker: BukkitTask? = null

    /** 몸이 잡혀 노예가 된 사람을 알려 준다. 본인은 접속해 있지 않다. */
    var onCaught: (UUID) -> Unit = {}

    init {
        game.hasBody = { it in bodies }
    }

    fun entityOf(owner: UUID): LivingEntity? = bodies[owner]?.entity

    // ── 나가고 들어오기 ───────────────────────────────────

    /** 나가는 주인의 몸을 남긴다. 접속 상태를 갱신하기 전에 불러야 한다. */
    fun leave(player: Player) {
        val session = game.session ?: return
        val seconds = settings[Keys.BODY_SECONDS]
        val id = player.uniqueId
        val color = session.colorOf(id) ?: return
        if (seconds <= 0 || session.team(color)?.ownerId != id) return
        if (player.isDead || holds.isPendingOrHeld(id)) return
        val distance = nearestHunter(session, color, player, holds) ?: return
        if (distance > settings.alertRange) return

        val entity = spawn(player) ?: return
        bodies[id] = Body(entity, seconds)

        session.hunterOf(color)?.let { hunter ->
            game.onlineMembers(hunter).forEach { it.sendMessage(Messages.targetLeftBody(seconds)) }
        }
        game.onlineMembers(color).filter { it != player }.forEach { it.sendMessage(Messages.ownerLeftBody(seconds)) }
    }

    /** 몸이 남아 있을 때 돌아왔으면 그 자리와 체력을 이어받는다. 이어받았으면 true */
    fun reclaim(player: Player): Boolean {
        val entity = bodies.remove(player.uniqueId)?.entity ?: return false
        if (!entity.isValid) return false

        player.teleport(entity.location)
        val max = player.getAttribute(Attribute.MAX_HEALTH)?.value ?: RoleService.DEFAULT_MAX_HEALTH
        player.health = entity.health.coerceAtMost(max)
        entity.remove()
        return true
    }

    private fun spawn(player: Player): Mannequin? = runCatching {
        player.world.spawn(player.location, Mannequin::class.java) { body ->
            // 스킨을 못 입혀도 몸은 남아야 한다.
            runCatching { body.profile = ResolvableProfile.resolvableProfile(player.playerProfile) }
                .onFailure { plugin.logger.warning("남은 몸에 스킨을 입히지 못했습니다: $it") }
            body.description = null
            body.isPersistent = false
            body.isCollidable = false
            body.equipment.armorContents = player.inventory.armorContents.map { it?.clone() }.toTypedArray()
            body.getAttribute(Attribute.MAX_HEALTH)?.baseValue =
                player.getAttribute(Attribute.MAX_HEALTH)?.baseValue ?: RoleService.DEFAULT_MAX_HEALTH
            body.addPotionEffects(player.activePotionEffects)
            body.health = player.health
        }
    }.onFailure {
        plugin.logger.warning("나간 주인의 몸을 남기지 못했습니다: ${it.message}")
    }.getOrNull()

    // ── 게임 흐름 ─────────────────────────────────────────

    override fun onGameStart(session: GameSession) {
        ticker = Bukkit.getScheduler().runTaskTimer(plugin, Runnable { tick() }, 20L, 20L)
    }

    override fun onGameEnd() {
        ticker?.cancel()
        ticker = null
        bodies.values.forEach { it.entity.remove() }
        bodies.clear()
    }

    private fun tick() {
        val expired = bodies.filterValues { --it.remaining <= 0 || !it.entity.isValid }
        if (expired.isEmpty()) return
        expired.forEach { (id, body) ->
            bodies.remove(id)
            body.entity.remove()
        }
        game.refreshPresence()
    }

    // ── 전투 ──────────────────────────────────────────────

    private fun ownerOf(entity: UUID): UUID? = bodies.entries.firstOrNull { it.value.entity.uniqueId == entity }?.key

    /** 헌터 팀의 공격만 통한다. 낙하, 용암, 몹, 다른 팀은 몸을 다치게 하지 못한다. */
    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    fun onDamage(event: EntityDamageEvent) {
        val owner = ownerOf(event.entity.uniqueId) ?: return
        if (!isHunter(event.damageSource.causingEntity as? Player, owner)) event.isCancelled = true
    }

    /** 맞고 돌아왔다가 바로 다시 나가는 것도 맞은 직후의 퇴장으로 보게 기록한다. */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    fun onDamageConfirmed(event: EntityDamageEvent) {
        val owner = ownerOf(event.entity.uniqueId) ?: return
        val hunter = event.damageSource.causingEntity as? Player ?: return
        combat.recordHit(hunter.uniqueId, owner, System.currentTimeMillis())
    }

    /** 용암이나 절벽으로 밀어 옮기지 못하게 한다. */
    @EventHandler(ignoreCancelled = true)
    fun onKnockback(event: EntityKnockbackEvent) {
        if (ownerOf(event.entity.uniqueId) != null) event.isCancelled = true
    }

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    fun onDeath(event: EntityDeathEvent) {
        val owner = ownerOf(event.entity.uniqueId) ?: return
        val session = game.session ?: return
        event.drops.clear()
        event.droppedExp = 0
        bodies.remove(owner)

        val hunter = (event.damageSource.causingEntity as? Player)?.uniqueId
        val hunterColor: ChainColor? = hunter?.let { session.colorOf(it) }
        val preyColor = session.colorOf(owner)
        if (hunterColor == null || preyColor == null || session.judgeDeath(owner, hunter) != DeathVerdict.CAPTURE) {
            game.refreshPresence()
            return
        }
        plugin.logger.info(
            "[body] ${Bukkit.getOfflinePlayer(owner).name}(${preyColor.name}) ← " +
                    "${Bukkit.getOfflinePlayer(hunter).name}(${hunterColor.name}) 나간 몸 : CAPTURE"
        )
        combat.forget(owner)
        onCaught(owner)
        game.capture(hunterColor, preyColor)
    }

    private fun isHunter(attacker: Player?, owner: UUID): Boolean =
        attacker != null && game.session?.relation(attacker.uniqueId, owner) == Relation.PREY
}
