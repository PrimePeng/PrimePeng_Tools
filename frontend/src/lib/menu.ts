export interface MenuItem {
  title: string
  icon?: string
  path?: string
  children?: MenuItem[]
}

// 后台侧边栏菜单（支持多级嵌套，对应模板的二级/三级结构）
export const menu: MenuItem[] = [
  { title: '仪表盘', icon: 'home', path: '/dashboard' },
  {
    title: '内容管理',
    icon: 'folder',
    children: [
      { title: '分类管理', path: '/categories' },
      {
        title: '工具管理',
        path: '/tools',
        children: [
          { title: '全部工具', path: '/tools' },
          { title: '待审核', path: '/tools?status=0' },
        ],
      },
    ],
  },
  { title: '接口管理', icon: 'api', path: '/apis' },
  { title: '用户管理', icon: 'user', path: '/users' },
  {
    title: '系统管理',
    icon: 'gear',
    children: [
      { title: '管理员', path: '/admins' },
      { title: '小程序管理', path: '/settings' },
      { title: '插件管理', path: '/plugins' },
    ],
  },
]
