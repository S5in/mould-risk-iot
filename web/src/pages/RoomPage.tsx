import { useEffect, useState } from 'react'
import { Link, useLocation, useParams } from 'react-router-dom'
import { Alert, Anchor, Card, Container, Group, Loader, Stack, Text, Title, Box } from '@mantine/core'
import { CartesianGrid, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { api, type Reading, type Risk } from '../api'
import RiskBadge from '../components/RiskBadge'
import { ago, stickyHeader } from '../format'

// One point on the chart: time as a number (ms) so the x-axis is to scale.
type Point = { t: number; temp: number; rh: number }

const hhmm = (t: number) => new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })

export default function RoomPage() {
  const { id = '' } = useParams() // the room id from the address /rooms/:id
  const roomName = (useLocation().state as { name?: string } | null)?.name ?? 'Room'
  const [risk, setRisk] = useState<Risk | null>(null)
  const [points, setPoints] = useState<Point[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    Promise.all([api.risk(id), api.readings(id, 24)])
      .then(([r, readings]) => {
        setRisk(r)
        setPoints(toPoints(readings))
      })
      .catch((e) => setError(e instanceof Error ? e.message : 'Something went wrong'))
  }, [id])

  return (
    <Container size="sm" py="md">
        <Box py="xs" mb="md" style={stickyHeader}>
        <Anchor component={Link} to="/" size="md" py={6} display="inline-block">← All rooms</Anchor>
        <Group justify="space-between">
          <Title order={3}>{roomName}</Title>
          {risk && <RiskBadge level={risk.level} stale={risk.stale} />}
        </Group>
      </Box>

      {error && <Alert color="red">{error}</Alert>}
      {!error && !points && <Group justify="center" py="xl"><Loader /></Group>}

      {risk && (
        <Text size="sm" c="dimmed" mb="md">
          Now: {risk.reading.temperature_c.toFixed(1)} °C · {risk.reading.humidity_rh.toFixed(1)}% RH · dew point{' '}
          {risk.dew_point_c.toFixed(1)} °C · {ago(risk.age_seconds)}
        </Text>
      )}

      {points && points.length === 0 && (
        <Text c="dimmed">No readings in the last 24 hours.</Text>
      )}

      {points && points.length > 0 && (
        <Stack>
          <Card withBorder radius="md">
            <Text fw={600} mb="xs">Humidity, last 24 hours (%)</Text>
            <ResponsiveContainer width="100%" height={220}>
              <LineChart data={points}>
                <CartesianGrid strokeDasharray="3 3" />
                <XAxis minTickGap={24} dataKey="t" type="number" scale="time" domain={['dataMin', 'dataMax']} tickFormatter={hhmm} />
                <YAxis domain={[30, 100]} width={36} />
                {/* The thresholds from the risk model, so the user sees why a room is medium or high */}
                <ReferenceLine y={60} stroke="orange" strokeDasharray="4 4" label={{ value: 'medium 60%', position: 'insideBottomLeft', fontSize: 11 }} />
                <ReferenceLine y={70} stroke="red" strokeDasharray="4 4" label={{ value: 'high 70%', position: 'insideBottomLeft', fontSize: 11 }} />
                <Tooltip labelFormatter={(t) => hhmm(Number(t))} formatter={(v) => [`${Number(v).toFixed(1)} %`, 'Humidity']} />
                <Line dataKey="rh" stroke="#228be6" dot={false} isAnimationActive={false} />
              </LineChart>
            </ResponsiveContainer>
          </Card>

          <Card withBorder radius="md">
            <Text fw={600} mb="xs">Temperature, last 24 hours (°C)</Text>
            <ResponsiveContainer width="100%" height={180}>
              <LineChart data={points}>
                <CartesianGrid strokeDasharray="3 3" />
                <XAxis minTickGap={24} dataKey="t" type="number" scale="time" domain={['dataMin', 'dataMax']} tickFormatter={hhmm} />
                <YAxis domain={[(min: number) => Math.floor(min - 1), (max: number) => Math.ceil(max + 1)]} allowDecimals={false} width={36} />
                <Tooltip labelFormatter={(t) => hhmm(Number(t))} formatter={(v) => [`${Number(v).toFixed(1)} °C`, 'Temperature']} />
                <Line dataKey="temp" stroke="#fa5252" dot={false} isAnimationActive={false} />
              </LineChart>
            </ResponsiveContainer>
          </Card>

          <Text size="xs" c="dimmed">{points.length} readings. Dashed lines are the risk thresholds.</Text>
        </Stack>
      )}
    </Container>
  )
}

// The API sends newest first; a chart wants oldest first.
function toPoints(readings: Reading[]): Point[] {
  return readings
    .map((r) => ({ t: new Date(r.time).getTime(), temp: r.temperature_c, rh: r.humidity_rh }))
    .reverse()
}