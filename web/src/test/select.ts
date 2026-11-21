import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'

/** Opens a shadcn Select by its trigger and picks the option with this name, as a user would. */
export async function pickOption(trigger: HTMLElement, option: string | RegExp) {
  await userEvent.click(trigger)
  await userEvent.click(await screen.findByRole('option', { name: option }))
}
