package yukams.app.background_locator_2

import com.google.android.gms.location.LocationRequest
import org.junit.Assert.assertEquals
import org.junit.Test

/** Keys are `LocationAccuracy` values from the Dart side. */
class LocationAccuracyTest {
    @Test
    fun highAndNavigationRequestHighAccuracy() {
        assertEquals(LocationRequest.PRIORITY_HIGH_ACCURACY, getAccuracy(3))
        assertEquals(LocationRequest.PRIORITY_HIGH_ACCURACY, getAccuracy(4))
    }

    @Test
    fun balancedStaysBalanced() {
        assertEquals(LocationRequest.PRIORITY_BALANCED_POWER_ACCURACY, getAccuracy(2))
    }
}
