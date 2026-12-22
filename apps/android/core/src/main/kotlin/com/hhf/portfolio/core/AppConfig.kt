package com.hhf.portfolio.core

/** Where the tracker the app shows is running. */
enum class AppMode {
    /** On this phone: the app runs the server itself, for itself alone. */
    ON_PHONE,

    /** On another machine: the app is a window onto an `hhf serve` there. */
    REMOTE,
}

/**
 * What the person chose in the app's settings.
 *
 * The server address is kept while the app is on the phone, so switching
 * there and back does not mean typing it again.
 */
data class AppConfig(
    /** Null until a choice has been made; see [effectiveMode]. */
    val mode: AppMode? = null,

    /** REMOTE: the server's origin, as [ServerAddress.parse] spelled it out. */
    val serverAddress: String = "",
) {
    /**
     * The mode the app runs in. With nothing chosen that is this phone, which
     * needs no setting up — when the app has a server in it ([canRunHere]).
     * Null means there is nothing to open until a server address is given:
     * a build without the server, or a REMOTE choice with no usable address.
     */
    fun effectiveMode(canRunHere: Boolean): AppMode? = when (mode) {
        AppMode.REMOTE -> if (remoteOrigin().isSuccess) AppMode.REMOTE else null
        AppMode.ON_PHONE, null -> if (canRunHere) AppMode.ON_PHONE else if (remoteOrigin().isSuccess) AppMode.REMOTE else null
    }

    /** REMOTE: the origin the web view opens, or the reason there is none. */
    fun remoteOrigin(): Result<Origin> = ServerAddress.parse(serverAddress)
}
