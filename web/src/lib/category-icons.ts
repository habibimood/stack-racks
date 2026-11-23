// The icons the category picker offers: Google Material Symbols (Rounded), from
// a font subset self-hosted in public/fonts (material-symbols-rounded.woff2).
// To add one, add its name here AND re-download the subset with the new names
// (see src/icons.css); a name missing from the font renders as text.

export const ICON_GROUPS: { title: string; icons: string[] }[] = [
  {
    title: 'Food & drink',
    icons: [
      'restaurant', 'local_dining', 'fastfood', 'lunch_dining', 'local_pizza', 'ramen_dining', 'bakery_dining',
      'local_cafe', 'coffee', 'local_bar', 'wine_bar', 'sports_bar', 'liquor', 'icecream', 'cake', 'egg',
      'nutrition', 'shopping_cart', 'local_grocery_store',
    ],
  },
  {
    title: 'Home & utilities',
    icons: [
      'home', 'house', 'apartment', 'cottage', 'bed', 'chair', 'kitchen', 'yard', 'cleaning_services',
      'local_laundry_service', 'home_repair_service', 'handyman', 'construction', 'build', 'plumbing',
      'electrical_services', 'bolt', 'water_drop', 'local_fire_department', 'lightbulb', 'wifi', 'router', 'tv',
      'smartphone', 'mail', 'cloud',
    ],
  },
  {
    title: 'Getting around',
    icons: [
      'directions_car', 'car_repair', 'local_gas_station', 'ev_station', 'local_parking', 'toll', 'local_taxi',
      'directions_bus', 'train', 'subway', 'two_wheeler', 'pedal_bike', 'flight', 'luggage', 'hotel', 'beach_access',
      'sailing', 'map', 'public', 'local_shipping',
    ],
  },
  {
    title: 'Shopping',
    icons: [
      'shopping_bag', 'storefront', 'local_mall', 'checkroom', 'diamond', 'watch', 'devices', 'computer',
      'headphones', 'photo_camera', 'sports_esports', 'toys', 'redeem', 'card_giftcard', 'celebration',
      'local_florist', 'menu_book', 'palette', 'newspaper',
    ],
  },
  {
    title: 'Health & care',
    icons: [
      'medical_services', 'local_hospital', 'local_pharmacy', 'medication', 'healing', 'dentistry', 'visibility',
      'psychology', 'health_and_safety', 'fitness_center', 'self_improvement', 'spa', 'content_cut', 'face',
    ],
  },
  {
    title: 'Family & giving',
    icons: [
      'child_care', 'school', 'family_restroom', 'elderly', 'pets', 'favorite', 'volunteer_activism', 'church',
      'local_library',
    ],
  },
  {
    title: 'Money & work',
    icons: [
      'payments', 'attach_money', 'paid', 'savings', 'account_balance', 'account_balance_wallet', 'local_atm',
      'credit_card', 'receipt_long', 'request_quote', 'money_off', 'currency_exchange', 'trending_up', 'show_chart',
      'swap_horiz', 'call_received', 'call_made', 'work', 'business_center', 'real_estate_agent', 'gavel', 'shield',
    ],
  },
  {
    title: 'Fun & subscriptions',
    icons: [
      'movie', 'theaters', 'live_tv', 'subscriptions', 'music_note', 'confirmation_number', 'stadium', 'casino',
      'sports_soccer', 'sports_basketball', 'sports_tennis', 'golf_course', 'pool', 'hiking', 'park',
    ],
  },
  { title: 'Other', icons: ['category', 'label', 'star', 'more_horiz', 'recycling'] },
]

export const ICONS: ReadonlySet<string> = new Set(ICON_GROUPS.flatMap((g) => g.icons))

/** The generic icon, for new categories and names this app's font doesn't have. */
export const DEFAULT_ICON = 'category'

/** iconOf("restaurant") === "restaurant"; an unknown name falls back to the generic icon. */
export function iconOf(name: string | null | undefined): string {
  return name && ICONS.has(name) ? name : DEFAULT_ICON
}

/** iconLabel("local_gas_station") === "Local gas station" */
export function iconLabel(name: string): string {
  const words = name.replace(/_/g, ' ')
  return words.charAt(0).toUpperCase() + words.slice(1)
}

/** Icons whose name or group matches every word of the query. */
export function searchIcons(query: string): { title: string; icons: string[] }[] {
  const words = query.toLowerCase().trim().split(/\s+/).filter(Boolean)
  if (words.length === 0) return ICON_GROUPS
  return ICON_GROUPS.map((g) => ({
    title: g.title,
    icons: g.icons.filter((i) => {
      const hay = `${i.replace(/_/g, ' ')} ${g.title.toLowerCase()}`
      return words.every((w) => hay.includes(w))
    }),
  })).filter((g) => g.icons.length > 0)
}
