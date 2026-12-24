package dev.ondee.panel.ui

import android.content.Context
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import dev.ondee.panel.data.HostRepository
import dev.ondee.panel.state.NightScheduleEvaluator

internal data class ThemeTargetViews(
    val rootView: FrameLayout,
    val panelContainer: LinearLayout,
    val topChrome: TopChromeHandles,
    val toastView: TextView,
    val standbyClockView: StandbyClockView,
)

/**
 * Resolves the effective panel theme (base host theme + local night-window override) and re-skins
 * root chrome and standby views without adding complexity to MainActivity.
 */
internal class PanelThemeController(
    private val context: Context,
    private val hostRepo: HostRepository,
    private val views: ThemeTargetViews,
    private val onThemeChanged: () -> Unit,
) {
    fun resolveEffectiveThemeId(
        hostId: String?,
        minuteOfDay: Int = NightScheduleEvaluator.currentLocalMinuteOfDay(),
    ): String {
        val base = ThemePalette.normalizeId(hostRepo.getPanelTheme(hostId))
        val standby = hostRepo.getStandbySettings(hostId)
        val nightOverride = NightScheduleEvaluator.resolveNightTheme(standby.night, minuteOfDay)
        return if (!nightOverride.isNullOrBlank()) ThemePalette.normalizeId(nightOverride) else base
    }

    fun applyForHost(hostId: String?, forceChromeRefresh: Boolean = false): Boolean {
        val effectiveId = resolveEffectiveThemeId(hostId)
        val changed = OndeeTheme.applyTheme(effectiveId)
        if (changed || forceChromeRefresh) {
            refreshChrome()
        }
        if (changed) {
            onThemeChanged()
        }
        return changed
    }

    fun refreshChrome() {
        views.rootView.background = OndeeTheme.canvasBackdropDrawable()
        views.panelContainer.background = OndeeTheme.canvasBackdropDrawable()
        views.topChrome.applyTheme(context)
        views.toastView.background =
            OndeeTheme.roundedCardDrawable(
                context = context,
                fillColor = OndeeTheme.SURFACE_ELEVATED,
                strokeColor = OndeeTheme.BORDER_ACTIVE,
                radiusDp = 12f,
            )
        views.toastView.setTextColor(OndeeTheme.TEXT_PRIMARY)
        views.standbyClockView.applyThemeColors()
    }
}
