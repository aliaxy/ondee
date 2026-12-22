package dev.ondee.panel.layout

import dev.ondee.panel.protocol.LauncherGrid
import dev.ondee.panel.protocol.LayoutAction
import dev.ondee.panel.protocol.MonitorPageData
import dev.ondee.panel.protocol.MonitorTemplate
import dev.ondee.panel.protocol.PageState
import dev.ondee.panel.protocol.Widget
import dev.ondee.panel.state.DisplayMode

data class LayoutSpec(
    val metricCols: Int,
    val metricRows: Int,
    val launcherCols: Int,
    val launcherRows: Int,
    val isPortrait: Boolean,
    val isCompact: Boolean,
) {
    val metricsPerPage: Int
        get() = metricCols * metricRows

    val launcherPerPage: Int
        get() = launcherCols * launcherRows
}

sealed interface PanelPage {
    data class Canvas(
        val pageIndex: Int,
        val pageId: String,
        val title: String = "",
        val widgets: List<Widget>,
        val cols: Int = 12,
        val rows: Int = 4,
        val isLegacyBento: Boolean = false,
    ) : PanelPage

    data class Metrics(
        val pageIndex: Int,
        val widgets: List<Widget>,
        val template: MonitorTemplate? = null,
    ) : PanelPage

    data class Launcher(
        val pageIndex: Int,
        val actions: List<LayoutAction>,
        val cols: Int = 4,
        val rows: Int = 2,
    ) : PanelPage
}

object ResponsiveLayout {
    /**
     * Computes responsive grid dimensions matching SPEC.md §5:
     * - Compact landscape (< 600 dp, e.g. LX04 533x320 dp): 2x2 metrics, 4x2 launcher
     * - Medium landscape (600..840 dp): 3x2 metrics, 5x2 launcher
     * - Large landscape (> 840 dp): 4x2 metrics, 6x3 launcher
     * - Portrait: vertical stacking (1x4 / 2x4 on phones, 2x3 / 4x3 on tablets)
     */
    fun computeSpec(widthDp: Int, heightDp: Int): LayoutSpec {
        val isPortrait = heightDp > widthDp
        if (isPortrait) {
            return if (widthDp >= 600) {
                LayoutSpec(
                    metricCols = 2,
                    metricRows = 3,
                    launcherCols = 4,
                    launcherRows = 3,
                    isPortrait = true,
                    isCompact = false,
                )
            } else {
                LayoutSpec(
                    metricCols = 1,
                    metricRows = 4,
                    launcherCols = 2,
                    launcherRows = 4,
                    isPortrait = true,
                    isCompact = true,
                )
            }
        }

        return when {
            widthDp < 600 ->
                LayoutSpec(
                    metricCols = 2,
                    metricRows = 2,
                    launcherCols = 4,
                    launcherRows = 2,
                    isPortrait = false,
                    isCompact = true,
                )
            widthDp <= 840 ->
                LayoutSpec(
                    metricCols = 3,
                    metricRows = 2,
                    launcherCols = 5,
                    launcherRows = 2,
                    isPortrait = false,
                    isCompact = false,
                )
            else ->
                LayoutSpec(
                    metricCols = 4,
                    metricRows = 2,
                    launcherCols = 6,
                    launcherRows = 3,
                    isPortrait = false,
                    isCompact = false,
                )
        }
    }

    fun buildPages(
        widgets: List<Widget>,
        actions: List<LayoutAction>,
        spec: LayoutSpec,
        monitorPages: List<MonitorPageData> = emptyList(),
        launcherGrid: LauncherGrid? = null,
    ): List<PanelPage> {
        val pages = ArrayList<PanelPage>()
        val hasCanvasPages = monitorPages.any { it.template == MonitorTemplate.CANVAS }
        when {
            monitorPages.isNotEmpty() -> {
                monitorPages.forEachIndexed { idx, mp ->
                    when (mp.template) {
                        MonitorTemplate.CANVAS ->
                            pages.add(
                                PanelPage.Canvas(
                                    pageIndex = idx,
                                    pageId = mp.id,
                                    title = mp.title,
                                    widgets = mp.widgets,
                                    cols = if (mp.cols > 0) mp.cols else 12,
                                    rows = if (mp.rows > 0) mp.rows else 4,
                                    isLegacyBento = false,
                                )
                            )
                        MonitorTemplate.BENTO_4X2 ->
                            pages.add(
                                PanelPage.Canvas(
                                    pageIndex = idx,
                                    pageId = mp.id,
                                    title = mp.title,
                                    widgets = mp.widgets,
                                    cols = if (mp.cols > 0) mp.cols else 4,
                                    rows = if (mp.rows > 0) mp.rows else 2,
                                    isLegacyBento = true,
                                )
                            )
                        else ->
                            pages.add(
                                PanelPage.Metrics(
                                    pageIndex = idx,
                                    widgets = mp.widgets,
                                    template = mp.template,
                                )
                            )
                    }
                }
            }
            widgets.isEmpty() -> {
                pages.add(PanelPage.Metrics(pageIndex = 0, widgets = emptyList()))
            }
            else -> {
                widgets.chunked(spec.metricsPerPage).forEachIndexed { idx, chunk ->
                    pages.add(PanelPage.Metrics(pageIndex = idx, widgets = chunk))
                }
            }
        }
        // Only append legacy standalone Launcher pages when server is NOT sending unified canvas
        // pages.
        if (!hasCanvasPages && actions.isNotEmpty()) {
            val lCols = launcherGrid?.cols ?: spec.launcherCols
            val lRows = launcherGrid?.rows ?: spec.launcherRows
            val perPage = (lCols * lRows).coerceAtLeast(1)
            actions.chunked(perPage).forEachIndexed { idx, chunk ->
                pages.add(
                    PanelPage.Launcher(
                        pageIndex = idx,
                        actions = chunk,
                        cols = lCols,
                        rows = lRows,
                    )
                )
            }
        }
        return pages
    }

    fun reportablePage(currentPage: PanelPage?, displayMode: DisplayMode): PageState =
        reportablePageState(currentPage, displayMode).first

    fun reportablePageState(
        currentPage: PanelPage?,
        displayMode: DisplayMode,
    ): Pair<PageState, String?> =
        when (displayMode) {
            DisplayMode.SLEEPING -> PageState.ASLEEP to null
            DisplayMode.STANDBY_CLOCK -> PageState.CLOCK to null
            DisplayMode.PAIRING -> PageState.CLOCK to null
            DisplayMode.PANEL ->
                when (currentPage) {
                    is PanelPage.Canvas ->
                        if (currentPage.isLegacyBento) {
                            PageState.HOME to null
                        } else {
                            PageState.CANVAS to currentPage.pageId
                        }
                    is PanelPage.Launcher -> PageState.LAUNCHER to null
                    is PanelPage.Metrics,
                    null -> PageState.METRICS to null
                }
        }
}
