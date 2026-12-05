function calendarDate(text: string, inheritedYear: string) {
  const parts =
    /^(?:(\d{4})\s*年\s*)?(\d{1,2})\s*月\s*(\d{1,2})\s*日$/.exec(text.trim()) ??
    /^(\d{4})-(\d{1,2})-(\d{1,2})$/.exec(text.trim())
  if (!parts) return ''
  const year = parts[1] ?? inheritedYear
  const iso = year + '-' + parts[2].padStart(2, '0') + '-' + parts[3].padStart(2, '0')
  const date = new Date(iso + 'T00:00:00Z')
  return year !== '0000' &&
    Number.isFinite(date.getTime()) &&
    date.toISOString().slice(0, 10) === iso
    ? iso
    : ''
}

export function disputeDateCorrection(text: string, confirmed: string) {
  const match =
    /^请?(?:把|将)?争议(?:日期|发生日期?)[ \t]*(?:从|由)([\d年月日 \t-]+)(?:改为|改成|更正为)([\d年月日 \t-]+)[。.]?$/u.exec(
      text.trim(),
    )
  if (!match) return
  const year = confirmed.slice(0, 4)
  const from = calendarDate(match[1], year)
  const to = calendarDate(match[2], year)
  if (!from || !to || !calendarDate(confirmed, year))
    return { notice: '日期无效，请核对年月日后重新提交。' }
  if (from !== confirmed) return { notice: '原日期与已确认的争议发生日不符，请核对后重新提交。' }
  if (to === confirmed) return { notice: '新日期与已确认值相同，已保留原日期及出处。' }
  return { value: to, notice: '请核对争议发生日的新旧值及出处。' }
}
