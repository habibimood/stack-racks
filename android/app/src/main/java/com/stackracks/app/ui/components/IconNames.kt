package com.stackracks.app.ui.components

// The Material Symbols the bundled font subset holds (res/font/material_symbols_rounded.ttf):
// the same icons the web picker offers (web/src/lib/category-icons.ts). To add icons, add them
// there and download a new TTF subset the same way (see web/src/icons.css; request the CSS with
// no browser user agent to get TrueType), then update this list.

const val DEFAULT_ICON = "category"

val BUNDLED_ICONS: Set<String> = setOf(
    "account_balance", "account_balance_wallet", "apartment", "attach_money", "bakery_dining",
    "beach_access", "bed", "bolt", "build", "business_center", "cake", "call_made",
    "call_received", "car_repair", "card_giftcard", "casino", "category", "celebration", "chair",
    "checkroom", "child_care", "church", "cleaning_services", "cloud", "coffee", "computer",
    "confirmation_number", "construction", "content_cut", "cottage", "credit_card",
    "currency_exchange", "dentistry", "devices", "diamond", "directions_bus", "directions_car",
    "egg", "elderly", "electrical_services", "ev_station", "face", "family_restroom", "fastfood",
    "favorite", "fitness_center", "flight", "gavel", "golf_course", "handyman", "headphones",
    "healing", "health_and_safety", "hiking", "home", "home_repair_service", "hotel", "house",
    "icecream", "kitchen", "label", "lightbulb", "liquor", "live_tv", "local_atm", "local_bar",
    "local_cafe", "local_dining", "local_fire_department", "local_florist", "local_gas_station",
    "local_grocery_store", "local_hospital", "local_laundry_service", "local_library",
    "local_mall", "local_parking", "local_pharmacy", "local_pizza", "local_shipping", "local_taxi",
    "luggage", "lunch_dining", "mail", "map", "medical_services", "medication", "menu_book",
    "money_off", "more_horiz", "movie", "music_note", "newspaper", "nutrition", "paid", "palette",
    "park", "payments", "pedal_bike", "pets", "photo_camera", "plumbing", "pool", "psychology",
    "public", "ramen_dining", "real_estate_agent", "receipt_long", "recycling", "redeem",
    "request_quote", "restaurant", "router", "sailing", "savings", "school", "self_improvement",
    "shield", "shopping_bag", "shopping_cart", "show_chart", "smartphone", "spa", "sports_bar",
    "sports_basketball", "sports_esports", "sports_soccer", "sports_tennis", "stadium", "star",
    "storefront", "subscriptions", "subway", "swap_horiz", "theaters", "toll", "toys", "train",
    "trending_up", "tv", "two_wheeler", "visibility", "volunteer_activism", "watch", "water_drop",
    "wifi", "wine_bar", "work", "yard"
)

/** App icons (not offered for categories), also in the bundled subset. */
val UI_ICONS: Set<String> = setOf(
    "chevron_left", "chevron_right", "close", "expand_more", "logout", "pie_chart", "search", "sell",
)
