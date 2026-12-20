package dev.ondee.panel.state

import dev.ondee.panel.protocol.PageState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PanelStateMachineTest {
    private val sm =
        PanelStateMachine(
            standbyDelayMs = 5_000L,
            sleepDelayMs = 600_000L,
            failoverDelayMs = 15_000L,
        )

    @Test
    fun allOfflineTransitionsToStandbyClockThenSleepThenAutoWake() {
        var step = sm.setHosts(PanelState(), listOf("win"), nowMs = 0L)
        assertEquals(DisplayMode.PANEL, step.state.displayMode)
        assertTrue(step.effects.contains(PanelEffect.ConnectHost("win")))

        // Host comes online.
        step = sm.onHostStatus(step.state, "win", HostStatus.ONLINE, nowMs = 1_000L)
        assertEquals(DisplayMode.PANEL, step.state.displayMode)
        assertNull(step.nextTickAtMs)

        // Host goes offline at t=10_000.
        step = sm.onHostStatus(step.state, "win", HostStatus.OFFLINE, nowMs = 10_000L)
        assertEquals(DisplayMode.PANEL, step.state.displayMode)
        assertEquals(15_000L, step.nextTickAtMs)

        // At t=15_000 (5s offline): enter standby clock, still keep screen on.
        step = sm.tick(step.state, nowMs = 15_000L)
        assertEquals(DisplayMode.STANDBY_CLOCK, step.state.displayMode)
        assertTrue(step.effects.contains(PanelEffect.ReportClientState(PageState.CLOCK)))
        assertFalse(step.effects.contains(PanelEffect.KeepScreenOn(false)))
        assertEquals(610_000L, step.nextTickAtMs)

        // At t=610_000 (10m offline): enter sleep, release screen on, start sleep probe.
        step = sm.tick(step.state, nowMs = 610_000L)
        assertEquals(DisplayMode.SLEEPING, step.state.displayMode)
        assertTrue(step.effects.contains(PanelEffect.KeepScreenOn(false)))
        assertTrue(step.effects.contains(PanelEffect.SleepProbe(true)))
        assertTrue(step.effects.contains(PanelEffect.ReportClientState(PageState.ASLEEP)))
        assertNull(step.nextTickAtMs)

        // Host comes back online at t=700_000: auto-wake and restore panel!
        step = sm.onHostStatus(step.state, "win", HostStatus.ONLINE, nowMs = 700_000L)
        assertEquals(DisplayMode.PANEL, step.state.displayMode)
        assertTrue(step.effects.contains(PanelEffect.WakeScreen))
        assertTrue(step.effects.contains(PanelEffect.KeepScreenOn(true)))
        assertTrue(step.effects.contains(PanelEffect.SleepProbe(false)))
        assertTrue(step.effects.contains(PanelEffect.ReportClientState(PageState.METRICS)))
    }

    @Test
    fun keepClockAlwaysOnPreventsAutoSleep() {
        var step = sm.setHosts(PanelState(keepClockAlwaysOn = true), listOf("win"), nowMs = 0L)
        step = sm.onHostStatus(step.state, "win", HostStatus.OFFLINE, nowMs = 1_000L)
        step = sm.tick(step.state, nowMs = 6_000L)
        assertEquals(DisplayMode.STANDBY_CLOCK, step.state.displayMode)
        assertNull(step.nextTickAtMs) // No sleep timer scheduled when always-on clock is enabled.

        step = sm.tick(step.state, nowMs = 900_000L)
        assertEquals(DisplayMode.STANDBY_CLOCK, step.state.displayMode)

        // Toggling always-on off after 10m immediately transitions to sleep.
        step = sm.setKeepClockAlwaysOn(step.state, enabled = false, nowMs = 900_000L)
        assertEquals(DisplayMode.SLEEPING, step.state.displayMode)
        assertTrue(step.effects.contains(PanelEffect.KeepScreenOn(false)))
    }

    @Test
    fun activeHostDisconnectOver15sAutoFailoversToHealthyHost() {
        var step = sm.setHosts(PanelState(), listOf("win", "mac"), nowMs = 0L)
        step = sm.onHostStatus(step.state, "win", HostStatus.ONLINE, nowMs = 1_000L)
        step = sm.onHostStatus(step.state, "mac", HostStatus.ONLINE, nowMs = 1_000L)
        assertEquals("win", step.state.activeHostId)

        // Active host drops at t=5_000 while mac stays online.
        step = sm.onHostStatus(step.state, "win", HostStatus.OFFLINE, nowMs = 5_000L)
        assertEquals("win", step.state.activeHostId)
        assertEquals(DisplayMode.PANEL, step.state.displayMode)
        assertEquals(20_000L, step.nextTickAtMs)

        // At t=19_999 still waiting.
        step = sm.tick(step.state, nowMs = 19_999L)
        assertEquals("win", step.state.activeHostId)

        // At t=20_000 (>= 15s offline): auto-failover to mac.
        step = sm.tick(step.state, nowMs = 20_000L)
        assertEquals("mac", step.state.activeHostId)
        assertTrue(step.effects.contains(PanelEffect.ConnectHost("mac")))
        assertNull(step.nextTickAtMs)
    }

    @Test
    fun secondaryHostReturningFromSleepSwitchesActiveHostAndWakes() {
        var step = sm.setHosts(PanelState(), listOf("win", "mac"), nowMs = 0L)
        step = sm.onHostStatus(step.state, "win", HostStatus.OFFLINE, nowMs = 0L)
        step = sm.onHostStatus(step.state, "mac", HostStatus.OFFLINE, nowMs = 0L)
        step = sm.tick(step.state, nowMs = 605_000L)
        assertEquals(DisplayMode.SLEEPING, step.state.displayMode)

        // Mac comes online while win is still offline.
        step = sm.onHostStatus(step.state, "mac", HostStatus.ONLINE, nowMs = 620_000L)
        assertEquals(DisplayMode.PANEL, step.state.displayMode)
        assertEquals("mac", step.state.activeHostId)
        assertTrue(step.effects.contains(PanelEffect.WakeScreen))
        assertTrue(step.effects.contains(PanelEffect.ConnectHost("mac")))
    }

    @Test
    fun pageSwitchEmitsClientStateUpdate() {
        var step = sm.setHosts(PanelState(), listOf("win"), nowMs = 0L)
        step = sm.onHostStatus(step.state, "win", HostStatus.ONLINE, nowMs = 100L)
        step = sm.onPageChanged(step.state, isLauncher = true, nowMs = 200L)
        assertTrue(step.effects.contains(PanelEffect.ReportClientState(PageState.LAUNCHER)))

        step = sm.onPageChanged(step.state, isLauncher = false, nowMs = 300L)
        assertTrue(step.effects.contains(PanelEffect.ReportClientState(PageState.METRICS)))
    }
}
