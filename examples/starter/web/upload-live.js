import Echo from 'laravel-echo'
import Pusher from 'pusher-js'

// The authenticated Flint form owns the HTTP receipt and channel auth request.
// This adapter only connects the host's existing native Echo transport.
export function connectUploadHints({ base, key, channel, authorize, notify, report }) {
  const configured = new URL(import.meta.url).searchParams.get('gateway')
  const gateway = configured ? new URL(configured) : base
  const client = new Pusher(key, {
    cluster: 'mt1',
    wsHost: gateway.hostname,
    wsPort: Number(gateway.port || '80'),
    wssPort: Number(gateway.port || '443'),
    forceTLS: gateway.protocol === 'https:',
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
  const reportConnection = ({ current }) => {
    report?.(['initialized', 'connecting', 'connected'].includes(current) ? 'connecting' : 'http')
  }
  client.connection.bind('state_change', reportConnection)
  reportConnection({ current: client.connection.state })
  echo.private(channel).subscribed(() => {
    // Show the connection only after the private channel accepts the subscription.
    report?.('websocket')
    notify()
  }).error(() => report?.('http')).listen('.UploadUpdated', notify)
  return () => {
    client.connection.unbind('state_change', reportConnection)
    echo.disconnect()
  }
}
