import { Badge, Container, Group, Text, Title } from '@mantine/core'

export default function App() {
  return (
    <Container size="sm" py="md">
      <Title order={2}>Mould Risk</Title>
      <Text c="dimmed">The dashboard will appear here.</Text>
      <Group mt="md">
        <Badge color="green">low</Badge>
        <Badge color="yellow">medium</Badge>
        <Badge color="red">high</Badge>
      </Group>
    </Container>
  )
}