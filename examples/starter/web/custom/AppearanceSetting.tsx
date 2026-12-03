import type { SettingComponentProps } from '@assurrussa/flint-react'

export default function AppearanceSetting({ setting }: SettingComponentProps) {
  return <p data-testid="consumer-appearance">Custom control for {setting.title}</p>
}
