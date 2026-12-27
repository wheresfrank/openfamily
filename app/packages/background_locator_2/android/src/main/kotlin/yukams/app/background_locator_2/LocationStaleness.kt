package yukams.app.background_locator_2

/** Decides when a silent location stream should be registered again. */
internal object LocationStaleness {
    /** Longer than the stationary request interval, so a healthy stationary
     *  stream is not restarted. */
    const val THRESHOLD_MS: Long = ActivityTransitionsManager.STILL_INTERVAL_MS + 5 * 60 * 1000L

    fun isStale(lastActivityAt: Long, now: Long): Boolean =
        now - lastActivityAt >= THRESHOLD_MS
}
