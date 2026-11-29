import type { IconName } from '@/components/Icon'

export type NavItem = {
  path: string
  icon: IconName
  label: string
}

export const navItems: NavItem[] = [
  { path: '/create', icon: 'sparkles', label: '生成工作台' },
  { path: '/inspiration', icon: 'lightbulb', label: '灵感中心' },
  { path: '/assets', icon: 'image', label: '素材库' },
  { path: '/projects', icon: 'layers', label: '项目' },
  { path: '/history', icon: 'clock', label: '任务管理' },
  { path: '/settings', icon: 'settings', label: '设置' },
]
