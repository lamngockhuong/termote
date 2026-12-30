import { memo, useMemo } from 'react'
import { useT } from '../i18n/i18n-context'
import { timeZoneChoices } from '../utils/time-zones'
import { visibleUnsafe } from '../utils/unsafe-chars'

interface Props {
  id: string
  value: string
  // The zone the form opened with: offered even when this browser does not
  // list it, also after another one is picked
  held: string
  onChange: (zone: string) => void
  className?: string
}

const option = (zone: string) => (
  <option key={zone} value={zone}>
    {visibleUnsafe(zone)}
  </option>
)

// Picks a time zone, the device's own first. Memoized: it holds some 400
// options, and the form around it renders on every keystroke.
export const TimeZoneSelect = memo(function TimeZoneSelect({
  id,
  value,
  held,
  onChange,
  className,
}: Props) {
  const { t } = useT()
  const { device, plain, regions } = useMemo(
    () => timeZoneChoices(held),
    [held],
  )
  return (
    <select
      id={id}
      value={value}
      onChange={(e) => onChange(e.target.value)}
      className={className}
    >
      <optgroup label={t('jobs.schedules.form.timezoneDevice')}>
        {option(device)}
      </optgroup>
      {plain.map(option)}
      {regions.map(({ region, zones }) => (
        <optgroup key={region} label={visibleUnsafe(region)}>
          {zones.map(option)}
        </optgroup>
      ))}
    </select>
  )
})
