import { Link } from 'react-router-dom'
import { useCallback, useEffect, useState } from 'react'
import { useDisclosure } from '@mantine/hooks'
import { Alert, Anchor, Button, Card, Collapse, Container, Group, Loader, Stack, Text, Title } from '@mantine/core'
import { api, ApiError, type Alert as AlertInfo, type Property, type Risk, type Room } from '../api'
import { useAuth } from '../auth'
import RiskBadge from '../components/RiskBadge'
import { ago, stickyHeader } from '../format'


type RoomView = { room: Room; risk: Risk | null } // risk is null when the room has no readings yet
type PropertyView = { property: Property; rooms: RoomView[] }

// Fetch properties, then each property's rooms, then each room's risk.
// Promise.all runs the requests in parallel instead of one after another.
async function loadProperties(): Promise<PropertyView[]> {
  const properties = await api.properties()
  return Promise.all(
    properties.map(async (property) => {
      const rooms = await api.rooms(property.id)
      const views = await Promise.all(
        rooms.map(async (room) => {
          try {
            return { room, risk: await api.risk(room.id) }
          } catch (e) {
            if (e instanceof ApiError && e.status === 404) return { room, risk: null }
            throw e
          }
        }),
      )
      return { property, rooms: views }
    }),
  )
}

export default function RoomsPage() {
  const { logout } = useAuth()
  const [data, setData] = useState<PropertyView[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [alerts, setAlerts] = useState<AlertInfo[]>([])

  const refresh = useCallback(() => {
    Promise.all([loadProperties(), api.alerts('open')])
      .then(([d, a]) => {
        setData(d)
        setAlerts(a)
        setError(null)
      })
      .catch((e) => setError(e instanceof Error ? e.message : 'Something went wrong'))
  }, [])

  // Load when the page opens, then every 60 seconds (nodes report every 30 s).
  useEffect(() => {
    refresh()
    const timer = setInterval(refresh, 60_000)
    return () => clearInterval(timer) // stop the timer when leaving the page
  }, [refresh])

  return (
    <Container size="sm" py="md">
      <Group justify="space-between" mb="md" py="xs" style={stickyHeader}>
        <Title order={3}>Rooms</Title>
        <Group gap="xs">
          <Button variant="default" size="sm" onClick={refresh}>Refresh</Button>
          <Button variant="subtle" size="sm" onClick={logout}>Sign out</Button>
        </Group>
      </Group>

      {error && <Alert color="red" mb="md">{error}</Alert>}
      {!data && !error && <Group justify="center" py="xl"><Loader /></Group>}

          {alerts.length > 0 && (
        <Alert color="red" mb="md" title={`${alerts.length} open alert${alerts.length > 1 ? 's' : ''}`}>
          <Stack gap={4}>
            {alerts.map((a) => (
              <Text key={a.id} size="sm">
                <b>{a.property_name}, {a.room_name}:</b> {a.reason}
              </Text>
            ))}
          </Stack>
        </Alert>
      )}

      {data && (
        <Stack>
          {data.map(({ property, rooms }) => (
            <Stack key={property.id} gap="xs">
              <Text fw={600} c="dimmed" tt="uppercase" size="xs">{property.name}</Text>
              {rooms.map(({ room, risk }) => <RoomCard key={room.id} room={room} risk={risk} />)}
            </Stack>
          ))}
          <Text size="xs" c="dimmed" ta="center" mt="md">
            Indicator only, based on air temperature and humidity. It is not a mould survey, a building
            inspection or health advice.
          </Text>
        </Stack>
      )}
    </Container>
  )
}

function RoomCard({ room, risk }: RoomView) {
  const [open, { toggle }] = useDisclosure(false)
  return (
    <Card withBorder radius="md" padding="md">
      <Group justify="space-between" align="flex-start" wrap="nowrap">
        <div>
          <Text fw={600}>{room.name}</Text>
          {risk ? (
            <Text size="sm" c="dimmed">
              {risk.reading.temperature_c.toFixed(1)} °C · {risk.reading.humidity_rh.toFixed(1)}% RH · dew point{' '}
              {risk.dew_point_c.toFixed(1)} °C · {ago(risk.age_seconds)}
            </Text>
          ) : (
            <Text size="sm" c="dimmed">No readings yet</Text>
          )}
        </div>
        {risk && <RiskBadge level={risk.level} stale={risk.stale} />}
      </Group>
      {risk && (
        <>
        <Group gap="md" mt="xs">
            <Anchor component="button" size="sm" onClick={toggle}>
            {open ? 'Hide reasons' : 'Why?'}
            </Anchor>
            <Anchor component={Link} to={`/rooms/${room.id}`} state={{ name: room.name }} size="sm">
            History →
            </Anchor>
        </Group>
          <Collapse expanded={open}>
            <Stack gap={2} mt={4}>
              {risk.reasons.map((r) => <Text key={r} size="sm">• {r}</Text>)}
            </Stack>
          </Collapse>
        </>
      )}
    </Card>
  )
}   