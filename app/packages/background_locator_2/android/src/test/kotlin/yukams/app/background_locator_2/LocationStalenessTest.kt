package yukams.app.background_locator_2

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LocationStalenessTest {
    @Test
    fun healthyStationaryStreamIsNotStale() {
        assertFalse(LocationStaleness.isStale(0L, ActivityTransitionsManager.STILL_INTERVAL_MS))
    }

    @Test
    fun silentStreamIsStaleAtThreshold() {
        assertFalse(LocationStaleness.isStale(0L, LocationStaleness.THRESHOLD_MS - 1))
        assertTrue(LocationStaleness.isStale(0L, LocationStaleness.THRESHOLD_MS))
    }
}
