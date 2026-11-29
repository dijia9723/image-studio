import { Link, useLocation } from 'react-router-dom'
import Icon from '@/components/Icon'
import { Button } from '@/components/ui/button'
import { navItems } from '@/routes/nav'

export default function MobileNav() {
  const { pathname } = useLocation()

  return (
    <nav className="fixed bottom-3 left-1/2 z-50 flex -translate-x-1/2 gap-1 rounded-xl border border-border bg-popover p-1.5 md:hidden">
      {navItems.map((item) => {
        const active = pathname === item.path
        return (
          <Button
            asChild
            key={item.path}
            variant={active ? 'default' : 'ghost'}
            size="icon"
            className="size-10 rounded-lg text-muted-foreground"
          >
            <Link to={item.path} aria-label={item.label}>
              <Icon name={item.icon} />
            </Link>
          </Button>
        )
      })}
    </nav>
  )
}
