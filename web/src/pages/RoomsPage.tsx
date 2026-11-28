import { useEffect, useState } from 'react'
import { Button, Container, Group, Text, Title } from '@mantine/core'
import { api, type Property } from '../api'
import { useAuth } from '../auth'

// Placeholder: proves the token works. Step 6 turns this into the real rooms page.
export default function RoomsPage() {
  const { logout } = useAuth()
  const [properties, setProperties] = useState<Property[]>([])

  useEffect(() => {
    api.properties().then(setProperties).catch(() => {})
  }, [])

  return (
    <Container size="sm" py="md">
      <Group justify="space-between">
        <Title order={3}>Rooms</Title>
        <Button variant="subtle" size="xs" onClick={logout}>Sign out</Button>
      </Group>
      <Text mt="md">Signed in. Your properties:</Text>
      {properties.map((p) => <Text key={p.id}>• {p.name}</Text>)}
    </Container>
  )
}