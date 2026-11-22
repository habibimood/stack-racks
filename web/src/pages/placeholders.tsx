import { Compass } from 'lucide-react'
import { Link } from 'react-router'

import { EmptyState } from '@/components/states'
import { Button } from '@/components/ui/button'

export const NotFoundPage = () => (
  <EmptyState
    icon={Compass}
    title="Page not found"
    action={
      <Button asChild variant="outline" size="sm">
        <Link to="/">Back to dashboard</Link>
      </Button>
    }
  >
    That page doesn't exist.
  </EmptyState>
)
