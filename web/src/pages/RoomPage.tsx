import { useEffect, useState } from 'react'
import { Link, useLocation, useParams } from 'react-router-dom'
import { Alert, Anchor, Box, Card, Container, Group, Loader, SegmentedControl, Stack, Text, Title } from '@mantine/core'
import { CartesianGrid, Line, LineChart, ReferenceLine, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { api, type HourlyReading, type Reading, type Risk } from '../api'
import RiskBadge from '../components/RiskBadge'
import { ago, stickyHeader } from '../format'

// One point on the chart: time as a number (ms) so the x-axis is to scale.
type Point = { t: number; temp: number; rh: number }
type Range = '24h' | '7d'

const hhmm = (t: number) => new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
const day = (t: number) => new Date(t).toLocaleDateString([], { weekday: 'short', day: 'numeric' })
const dayTime = (t: number) => `${day(t)} ${hhmm(t)}`

export default function RoomPage() {
  const { id = '' } = useParams() // the room id from the address /rooms/:id
  const roomName = (useLocation().state as { name?: string } | null)?.name ?? 'Room'
  const [range, setRange] = useState<Range>('24h')
  const [risk, setRisk] = useState<Risk | null>(null)
  const [points, setPoints] = useState<Point[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  const fail = (e: unknown) => setError(e instanceof Error ? e.message : 'Something went wrong')

  // The risk badge and "Now" line: load once per room.
  useEffect(() => {
    api.risk(id).then(setRisk).catch(fail)
  }, [id])

  // The charts: raw readings for 24 hours, hourly averages for 7 days.
  useEffect(() => {
    const load = range === '24h'
      ? api.readings(id, 24).then(toPoints)
      : api.hourly(id, 7).then(hourlyToPoints)
    load.then(setPoints).catch(fail)
  }, [id, range])

  const is7d = range === '7d'
  const period = is7d ? 'last 7 days, hourly average' : 'last 24 hours'
  const xAxis = {
    dataKey: 't',
    type: 'number' as const,
    scale: 'time' as const,
    domain: ['dataMin', 'dataMax'],
    tickFormatter: is7d ? day : hhmm,
    ticks: is7d && points ? midnights(points) : undefined, // one tick per day, at midnight
    minTickGap: 24,
  }
  const tooltipLabel = (t: unknown) => (is7d ? dayTime : hhmm)(Number(t))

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

      {risk && (
        <Text size="sm" c="dimmed" mb="md">
          Now: {risk.reading.temperature_c.toFixed(1)} °C · {risk.reading.humidity_rh.toFixed(1)}% RH · dew point{' '}
          {risk.dew_point_c.toFixed(1)} °C · {ago(risk.age_seconds)}
        </Text>
      )}

      <SegmentedControl
        fullWidth mb="md"
        value={range}
        onChange={(v) => { setRange(v as Range); setPoints(null) }}
        data={[{ label: '24 hours', value: '24h' }, { label: '7 days', value: '7d' }]}
      />

      {!error && !points && <Group justify="center" py="xl"><Loader /></Group>}

      {points && points.length === 0 && (
        <Text c="dimmed">No readings in the {is7d ? 'last 7 days' : 'last 24 hours'}.</Text>
      )}

      {points && points.length > 0 && (
        <Stack>
          <Card withBorder radius="md">
            <Text fw={600} mb="xs">Humidity, {period} (%)</Text>
            <ResponsiveContainer width="100%" height={220}>
              <LineChart data={points}>
                <CartesianGrid strokeDasharray="3 3" />
                <XAxis {...xAxis} />
                <YAxis domain={[30, 100]} width={36} />
                {/* The thresholds from the risk model, so the user sees why a room is medium or high */}
                <ReferenceLine y={60} stroke="orange" strokeDasharray="4 4" label={{ value: 'medium 60%', position: 'insideBottomLeft', fontSize: 11 }} />
                <ReferenceLine y={70} stroke="red" strokeDasharray="4 4" label={{ value: 'high 70%', position: 'insideBottomLeft', fontSize: 11 }} />
                <Tooltip labelFormatter={tooltipLabel} formatter={(v) => [`${Number(v).toFixed(1)} %`, 'Humidity']} />
                <Line dataKey="rh" stroke="#228be6" dot={false} isAnimationActive={false} />
              </LineChart>
            </ResponsiveContainer>
          </Card>

          <Card withBorder radius="md">
            <Text fw={600} mb="xs">Temperature, {period} (°C)</Text>
            <ResponsiveContainer width="100%" height={180}>
              <LineChart data={points}>
                <CartesianGrid strokeDasharray="3 3" />
                <XAxis {...xAxis} />
                <YAxis domain={[(min: number) => Math.floor(min - 1), (max: number) => Math.ceil(max + 1)]} allowDecimals={false} width={36} />
                <Tooltip labelFormatter={tooltipLabel} formatter={(v) => [`${Number(v).toFixed(1)} °C`, 'Temperature']} />
                <Line dataKey="temp" stroke="#fa5252" dot={false} isAnimationActive={false} />
              </LineChart>
            </ResponsiveContainer>
          </Card>

          <Text size="xs" c="dimmed">
            {points.length} {is7d ? 'hourly averages' : 'readings'}. Dashed lines are the risk thresholds.
          </Text>
        </Stack>
      )}
    </Container>
  )
}

// The API sends raw readings newest first; a chart wants oldest first.
function toPoints(readings: Reading[]): Point[] {
  return readings
    .map((r) => ({ t: new Date(r.time).getTime(), temp: r.temperature_c, rh: r.humidity_rh }))
    .reverse()
}

// Hourly averages already come oldest first.
function hourlyToPoints(hours: HourlyReading[]): Point[] {
  return hours.map((h) => ({ t: new Date(h.hour).getTime(), temp: h.temperature_c, rh: h.humidity_rh }))
}

// Local midnights inside the data's time range, so the 7-day axis has one tick per day.
function midnights(points: Point[]): number[] {
  if (points.length === 0) return []
  const end = points[points.length - 1].t
  const d = new Date(points[0].t)
  d.setHours(24, 0, 0, 0) // the first midnight after the first point
  const out: number[] = []
  for (; d.getTime() <= end; d.setDate(d.getDate() + 1)) out.push(d.getTime())
  return out
}