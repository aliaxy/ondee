package dev.ondee.panel.layout

import dev.ondee.panel.protocol.LauncherGrid
import dev.ondee.panel.protocol.LayoutAction
import dev.ondee.panel.protocol.MonitorPageData
import dev.ondee.panel.protocol.MonitorTemplate
import dev.ondee.panel.protocol.PageState
import dev.ondee.panel.protocol.Widget
import dev.ondee.panel.protocol.WidgetKind
import dev.ondee.panel.state.DisplayMode
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ResponsiveLayoutTest {
    @Test
    fun computeSpecMatchesBreakpoints() {
        // LX04: 800x480 @ 240dpi = 533x320 dp
        val lx04 = ResponsiveLayout.computeSpec(533, 320)
        assertEquals(2, lx04.metricCols)
        assertEquals(2, lx04.metricRows)
        assertEquals(4, lx04.launcherCols)
        assertEquals(2, lx04.launcherRows)
        assertFalse(lx04.isPortrait)
        assertTrue(lx04.isCompact)

        // Medium landscape (600..840 dp)
        val medium = ResponsiveLayout.computeSpec(720, 400)
        assertEquals(3, medium.metricCols)
        assertEquals(2, medium.metricRows)
        assertEquals(5, medium.launcherCols)
        assertEquals(2, medium.launcherRows)

        // Large tablet landscape (> 840 dp)
        val tablet = ResponsiveLayout.computeSpec(1024, 640)
        assertEquals(4, tablet.metricCols)
        assertEquals(2, tablet.metricRows)
        assertEquals(6, tablet.launcherCols)
        assertEquals(3, tablet.launcherRows)

        // Portrait phone
        val portrait = ResponsiveLayout.computeSpec(360, 740)
        assertEquals(1, portrait.metricCols)
        assertEquals(4, portrait.metricRows)
        assertEquals(2, portrait.launcherCols)
        assertEquals(4, portrait.launcherRows)
        assertTrue(portrait.isPortrait)
    }

    @Test
    fun buildPagesPaginatesPushedWidgetsAndLauncherItemsOnLx04() {
        val spec = ResponsiveLayout.computeSpec(533, 320)
        val widgets =
            (1..6).map { i ->
                Widget(id = "w$i", kind = WidgetKind.METRIC, label = "W$i", value = "$i")
            }
        val actions =
            (1..10).map { i ->
                LayoutAction(id = "a$i", label = "App $i")
            }

        val pages = ResponsiveLayout.buildPages(widgets, actions, spec)
        assertEquals(4, pages.size)

        val m0 = pages[0] as PanelPage.Metrics
        val m1 = pages[1] as PanelPage.Metrics
        val l0 = pages[2] as PanelPage.Launcher
        val l1 = pages[3] as PanelPage.Launcher

        assertEquals(4, m0.widgets.size)
        assertEquals(2, m1.widgets.size)
        assertEquals(8, l0.actions.size)
        assertEquals(2, l1.actions.size)

        assertEquals(PageState.METRICS, ResponsiveLayout.reportablePage(m0, DisplayMode.PANEL))
        assertEquals(PageState.LAUNCHER, ResponsiveLayout.reportablePage(l0, DisplayMode.PANEL))
        assertEquals(
            PageState.CLOCK,
            ResponsiveLayout.reportablePage(m0, DisplayMode.STANDBY_CLOCK),
        )
        assertEquals(PageState.ASLEEP, ResponsiveLayout.reportablePage(l0, DisplayMode.SLEEPING))
    }

    @Test
    fun buildPagesKeepsEmptyMetricsPlaceholderWhenNoDataYet() {
        val spec = ResponsiveLayout.computeSpec(533, 320)
        val pages = ResponsiveLayout.buildPages(emptyList(), emptyList(), spec)
        assertEquals(1, pages.size)
        assertTrue(pages[0] is PanelPage.Metrics)
    }

    @Test
    fun buildPagesUsesServerMonitorTemplatesWhenPresent() {
        val spec = ResponsiveLayout.computeSpec(533, 320)
        val mp =
            listOf(
                MonitorPageData(
                    id = "p1",
                    title = "Core",
                    template = MonitorTemplate.HERO_LEFT_2,
                    widgets =
                        listOf(
                            Widget(
                                id = "cpu",
                                kind = WidgetKind.SPARKLINE,
                                label = "CPU",
                                value = "22",
                            )
                        ),
                ),
                MonitorPageData(
                    id = "p2",
                    title = "Sensors",
                    template = MonitorTemplate.GRID_3X2,
                    widgets =
                        listOf(
                            Widget(
                                id = "disk",
                                kind = WidgetKind.METRIC,
                                label = "DISK",
                                value = "40",
                            )
                        ),
                ),
            )
        val pages = ResponsiveLayout.buildPages(emptyList(), emptyList(), spec, mp)
        assertEquals(2, pages.size)
        val m0 = pages[0] as PanelPage.Metrics
        val m1 = pages[1] as PanelPage.Metrics
        assertEquals(MonitorTemplate.HERO_LEFT_2, m0.template)
        assertEquals(MonitorTemplate.GRID_3X2, m1.template)

        val customActions = (1..10).map { i -> LayoutAction(id = "a$i", label = "App $i") }
        val customPages =
            ResponsiveLayout.buildPages(
                widgets = emptyList(),
                actions = customActions,
                spec = spec,
                monitorPages = mp,
                launcherGrid = LauncherGrid(3, 3),
            )
        val l0 = customPages[2] as PanelPage.Launcher
        val l1 = customPages[3] as PanelPage.Launcher
        assertEquals(3, l0.cols)
        assertEquals(3, l0.rows)
        assertEquals(9, l0.actions.size)
        assertEquals(1, l1.actions.size)
    }

    @Test
    fun buildPagesMapsBentoHomeAndReportsHomePageState() {
        val spec = ResponsiveLayout.computeSpec(533, 320)
        val homeData =
            MonitorPageData(
                id = "home",
                title = "Home",
                template = MonitorTemplate.BENTO_4X2,
                cols = 4,
                rows = 2,
                widgets =
                    listOf(Widget(id = "c1", kind = WidgetKind.CLOCK, x = 0, y = 0, w = 2, h = 1)),
            )
        val pages = ResponsiveLayout.buildPages(emptyList(), emptyList(), spec, listOf(homeData))
        assertEquals(1, pages.size)
        val bento = pages[0] as PanelPage.Canvas
        assertEquals(4, bento.cols)
        assertEquals(2, bento.rows)
        assertTrue(bento.isLegacyBento)
        assertEquals(PageState.HOME, ResponsiveLayout.reportablePage(bento, DisplayMode.PANEL))
    }

    @Test
    fun buildPagesMapsCanvasPagesWithoutAppendingLegacyLauncherAndReportsPageId() {
        val spec = ResponsiveLayout.computeSpec(533, 320)
        val canvasPages =
            listOf(
                MonitorPageData(
                    id = "home",
                    title = "Home",
                    template = MonitorTemplate.CANVAS,
                    cols = 12,
                    rows = 4,
                    widgets =
                        listOf(
                            Widget(id = "c1", kind = WidgetKind.CLOCK, x = 0, y = 0, w = 6, h = 2)
                        ),
                ),
                MonitorPageData(
                    id = "launcher-1",
                    title = "Launcher",
                    template = MonitorTemplate.CANVAS,
                    cols = 12,
                    rows = 4,
                    widgets =
                        listOf(
                            Widget(
                                id = "g1",
                                kind = WidgetKind.ACTION_GRID,
                                x = 0,
                                y = 0,
                                w = 12,
                                h = 4,
                                density = "compact",
                            )
                        ),
                ),
            )
        val actions = listOf(LayoutAction(id = "a1", label = "App 1"))
        val pages = ResponsiveLayout.buildPages(emptyList(), actions, spec, canvasPages)
        // Must NOT auto-append legacy PanelPage.Launcher when server sends unified canvas pages.
        assertEquals(2, pages.size)
        val p0 = pages[0] as PanelPage.Canvas
        val p1 = pages[1] as PanelPage.Canvas
        assertEquals(12, p0.cols)
        assertEquals(4, p0.rows)
        assertFalse(p0.isLegacyBento)
        assertEquals(
            PageState.CANVAS to "home",
            ResponsiveLayout.reportablePageState(p0, DisplayMode.PANEL),
        )
        assertEquals(
            PageState.CANVAS to "launcher-1",
            ResponsiveLayout.reportablePageState(p1, DisplayMode.PANEL),
        )
        assertEquals(
            PageState.CLOCK to null,
            ResponsiveLayout.reportablePageState(p0, DisplayMode.STANDBY_CLOCK),
        )
    }
}
