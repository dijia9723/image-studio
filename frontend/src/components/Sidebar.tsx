import { Link, useLocation } from 'react-router-dom'
import Icon from '@/components/Icon'
import { Button } from '@/components/ui/button'
import { navItems, type NavItem } from '@/routes/nav'
import { cn } from '@/lib/utils'

function NavButton({ item, active }: { item: NavItem; active: boolean }) {
  return (
    <Button
      asChild
      variant="ghost"
      size="icon"
      className={cn(
        'relative size-9 rounded-md text-muted-foreground hover:bg-accent hover:text-foreground',
        active && 'bg-primary/15 text-[#a79eff] hover:bg-primary/20 hover:text-[#b7afff]',
      )}
    >
      <Link to={item.path} title={item.label}>
        <Icon name={item.icon} size={17} />
        {active && <span className="absolute -left-2 h-4 w-0.5 rounded-r bg-[#8d80ff]" />}
      </Link>
    </Button>
  )
}

export default function Sidebar() {
  const { pathname } = useLocation()
  const settings = navItems[navItems.length - 1]

  return (
    <aside className="fixed bottom-0 left-0 top-11 z-30 hidden w-13 flex-col items-center border-r border-border bg-background py-2 md:flex">
      <nav className="flex flex-col items-center gap-1">
        {navItems.slice(0, -1).map((item) => (
          <NavButton key={item.path} item={item} active={pathname === item.path} />
        ))}
      </nav>
      <div className="mt-auto flex w-full flex-col items-center border-t border-border pt-3">
        <NavButton item={settings} active={pathname === settings.path} />
      </div>
    </aside>
  )
}
