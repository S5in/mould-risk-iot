import { useState, type FormEvent } from 'react'
import { Alert, Button, Container, Paper, PasswordInput, Stack, Text, TextInput, Title } from '@mantine/core'
import { ApiError } from '../api'
import { useAuth } from '../auth'

export default function LoginPage() {
  const { login } = useAuth()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  async function submit(e: FormEvent) {
    e.preventDefault() // stop the browser reloading the page
    setError(null)
    setBusy(true)
    try {
      await login(email.trim(), password)
    } catch (err) {
      // Same message as the API for any wrong email or password.
      setError(err instanceof ApiError && err.status === 401 ? 'Invalid email or password.' : 'Could not reach the server.')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Container size={420} py="xl">
      <Title order={2} ta="center">Mould Risk</Title>
      <Text c="dimmed" size="sm" ta="center" mb="lg">Sign in to see your properties</Text>
      <Paper withBorder p="lg" radius="md">
        <form onSubmit={submit}>
          <Stack>
            <TextInput size="md" label="Email" type="email" autoComplete="username" required
              value={email} onChange={(e) => setEmail(e.currentTarget.value)} />
            <PasswordInput size="md" label="Password" autoComplete="current-password" required
              value={password} onChange={(e) => setPassword(e.currentTarget.value)} />
            {error && <Alert color="red" variant="light">{error}</Alert>}
            <Button size="md" type="submit" loading={busy} fullWidth>Sign in</Button>
          </Stack>
        </form>
      </Paper>
    </Container>
  )
}