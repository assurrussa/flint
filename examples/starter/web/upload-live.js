import Echo from 'laravel-echo'
import Pusher from 'pusher-js'

// The authenticated Flint form owns the HTTP receipt and channel auth request.
// This adapter only connects the host's existing native Echo transport.
export function connectUploadHints({ base, key, channel, authorize, notify }) {
  const client = new Pusher(key, {
    cluster: 'mt1',
    wsHost: base.hostname,
    wsPort: Number(base.port || '80'),
    wssPort: Number(base.port || '443'),
    forceTLS: base.protocol === 'https:',
    enabledTransports: ['ws', 'wss'],
    disableStats: true,
    channelAuthorization: {
      customHandler({ socketId, channelName }, complete) {
        void authorize(socketId, channelName).then(
          token => {
            if (client.connection.socket_id !== socketId) {
              complete(new Error('Upload subscription expired.'), null)
              return
            }
            complete(null, token)
          },
          error => complete(error instanceof Error ? error : new Error('Upload subscription unavailable.'), null),
        )
      },
    },
  })
  const echo = new Echo({ broadcaster: 'reverb', client })
  echo.private(channel).subscribed(notify).listen('.UploadUpdated', notify)
  return () => echo.disconnect()
}
