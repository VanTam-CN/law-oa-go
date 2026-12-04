import { CommentOutlined, RightOutlined, AimOutlined } from '@ant-design/icons'
import { Link } from 'react-router'
import './AssistantStart.css'

export default function AssistantStart() {
  return (
    <main className='intake-start' aria-labelledby='intake-start-title'>
      <header>
        <h1 id='intake-start-title'>接案助手</h1>
        <nav aria-label='接案工具'>
          <Link to='/case/create?mode=assistant'>接案草稿</Link>
          <Link to='/settings'>模型设置</Link>
        </nav>
      </header>
      <div className='intake-start-options'>
        <Link to='/case/create?coach=guide' aria-labelledby='intake-guide-label'>
          <AimOutlined className='intake-start-icon' aria-hidden />
          <strong id='intake-guide-label'>带我接案</strong>
          <span>跟着提示选客户、填表，再做利冲检查。</span>
          <RightOutlined className='intake-start-next' aria-hidden />
        </Link>
        <Link to='/case/create?coach=talk' aria-labelledby='intake-talk-label'>
          <CommentOutlined className='intake-start-icon' aria-hidden />
          <strong id='intake-talk-label'>描述案情，帮我办理</strong>
          <span>说出案情，核对填入表单的内容，随时切换到分步引导。</span>
          <RightOutlined className='intake-start-next' aria-hidden />
        </Link>
      </div>
      <Link to='/assistant?mode=prepare'>只整理案情原文</Link>
    </main>
  )
}
