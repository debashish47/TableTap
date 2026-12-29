# Product Requirements Document (PRD)

## QR-Based Restaurant Ordering and Table Management System

**Version:** 1.1\
**Date:** 29 December 2026\
**Status:** Draft --- MVP scope with incremental AI-assisted implementation plan\
**Working product name:** TableTap

------------------------------------------------------------------------

## 1. Product overview

### 1.1 Summary

Build a mobile-first web application that lets restaurant guests scan a
QR code placed on a dining table, identify themselves using their name,
phone number and date of birth, verify their phone number with an OTP,
enter a waiter-issued table activation key, browse the restaurant's
menu, customize items, add them to a cart and place orders.

Restaurant staff use separate interfaces to activate and close tables,
manage orders, and update kitchen preparation status. Restaurant
administrators manage menu data, customizations, staff and promotional
campaigns.

The first release is a single-restaurant MVP, but the data model should
support multiple restaurants without requiring a fundamental redesign.

### 1.2 Problem statement

Traditional table ordering relies on staff manually taking orders and
relaying them to the kitchen. This can create avoidable waiting,
order-entry errors and limited visibility for guests. The product
digitizes ordering while preserving waiter-controlled table activation.

### 1.3 Goals

-   Make table ordering possible from a guest's own phone without
    installing an app.
-   Verify guest phone numbers before allowing ordering.
-   Collect guest name and date of birth for customer profiles and
    birthday promotions.
-   Ensure only guests with a valid table session can place orders for
    that table.
-   Support configurable item customizations and accurate server-side
    pricing.
-   Give kitchen staff a real-time view of incoming orders.
-   Give waiters control over table activation and closure.
-   Preserve order and price history even when menu data changes.
-   Obtain explicit, auditable consent before sending promotional
    communications.

### 1.4 Non-goals for MVP

-   Native iOS or Android applications.
-   Delivery logistics, driver assignment or delivery tracking.
-   Full POS/accounting integrations.
-   Loyalty points, referral programs or stored-value wallets.
-   Advanced inventory procurement.
-   Multi-location franchise analytics.
-   Automated marketing journeys beyond basic birthday/promotion
    eligibility.
-   Online payment processing unless added as a separately scoped
    release.

------------------------------------------------------------------------

## 2. Users and roles

  -----------------------------------------------------------------------
  Role                    Description             Primary capabilities
  ----------------------- ----------------------- -----------------------
  Guest/customer          Person dining at a      Register/login, verify
                          table                   phone, activate table,
                                                  browse menu, customize,
                                                  order, view own orders

  Waiter                  Front-of-house staff    View tables, generate
                                                  activation keys, view
                                                  table orders, mark
                                                  served, close table

  Kitchen staff           Food preparation staff  View incoming orders,
                                                  accept/reject, update
                                                  preparation status

  Restaurant admin        Restaurant operator     Manage menu, tables,
                                                  staff, settings,
                                                  promotions and reports

  Platform admin          Operator of the SaaS    Manage restaurants and
                          platform (future)       platform-level
                                                  configuration
  -----------------------------------------------------------------------

### 2.1 Authorization principles

-   Every staff API must require an authenticated staff identity and
    role authorization.
-   A guest can access only their own profile and orders, plus
    orders/status information explicitly associated with their active
    table session.
-   A guest cannot activate a table without a valid QR token and
    waiter-issued activation key.
-   A restaurant's data must never be accessible to another restaurant.
-   Admin actions affecting prices, menu availability, table sessions or
    promotions must be auditable.

------------------------------------------------------------------------

## 3. User journeys

### 3.1 First-time guest journey

1.  Guest scans the table QR code.
2.  Web app resolves the opaque QR token and identifies the restaurant
    and table.
3.  Guest sees the registration form.
4.  Guest enters:
    -   Full name
    -   Mobile number, including country code
    -   Date of birth
    -   Optional promotional communication preference (unchecked by
        default)
5.  Guest submits the form.
6.  Backend creates or updates a pending customer profile and sends an
    OTP to the supplied phone number.
7.  Guest enters the OTP.
8.  Backend verifies the OTP and creates an authenticated customer
    session.
9.  Guest is prompted to enter the table activation key supplied by the
    waiter.
10. Backend validates the key and creates or joins the active table
    session.
11. Guest can browse the menu, customize items and place orders.

### 3.2 Returning guest journey

1.  Guest scans a QR code.
2.  If a valid customer session exists, skip name, phone and OTP
    screens.
3.  If no valid session exists, request phone number and OTP. Retrieve
    the existing customer profile after successful verification.
4.  Do not overwrite a previously verified name or date of birth
    silently. Allow profile edits through an authenticated profile flow.
5.  Guest enters the table activation key unless already associated with
    the same active table session.
6.  Guest proceeds to the menu.

### 3.3 Waiter journey

1.  Waiter signs in.
2.  Waiter selects an available table.
3.  Waiter activates the table.
4.  Backend creates a cryptographically random, short-lived, single-use
    activation key.
5.  Waiter shares the key verbally or through an approved staff
    workflow.
6.  Waiter can view orders associated with the table.
7.  Waiter marks orders as served when appropriate.
8.  Waiter closes the table session after the guests leave and any
    required settlement workflow is complete.

### 3.4 Kitchen journey

1.  Kitchen staff sign in to the kitchen dashboard.
2.  New orders appear in real time, with a polling fallback.
3.  Staff inspect item names, quantities, selected options, notes and
    table number.
4.  Staff accept or reject the order, with a reason when rejected.
5.  Staff update preparation status.
6.  The guest and waiter see status changes.

### 3.5 Admin journey

1.  Admin signs in.
2.  Admin creates menu categories and menu items.
3.  Admin configures customization groups and options.
4.  Admin configures tables and QR tokens.
5.  Admin manages staff access and restaurant settings.
6.  Admin views orders and basic sales/customer metrics.
7.  Admin creates promotional campaigns and defines eligibility, subject
    to consent and applicable law.

------------------------------------------------------------------------

## 4. Functional requirements

Priority definitions: **P0** = required for MVP; **P1** = important next
release; **P2** = later enhancement.

### 4.1 QR code and table discovery

  -------------------------------------------------------------------------
  ID                Priority          Requirement       Acceptance criteria
  ----------------- ----------------- ----------------- -------------------
  QR-01             P0                Each table has a  Scanning the QR
                                      unique QR token.  opens the correct
                                                        restaurant/table
                                                        context.

  QR-02             P0                QR token must be  Token is generated
                                      opaque and        using a
                                      unguessable.      cryptographically
                                                        secure random
                                                        generator; table
                                                        IDs are not exposed
                                                        as the security
                                                        mechanism.

  QR-03             P0                Backend validates Invalid, revoked or
                                      QR token.         unknown tokens
                                                        cannot proceed to
                                                        activation.

  QR-04             P0                Admin can create, Regenerating a
                                      disable and       token invalidates
                                      regenerate table  the old token.
                                      QR codes.         

  QR-05             P0                QR context is     After
                                      retained through  authentication,
                                      login and OTP     guest returns to
                                      verification.     the table
                                                        activation step for
                                                        the scanned table.

  QR-06             P1                QR landing page   Guest can identify
                                      shows restaurant  the intended
                                      branding and      restaurant/table
                                      table number.     before entering
                                                        details.
  -------------------------------------------------------------------------

### 4.2 Customer registration and authentication

  --------------------------------------------------------------------------
  ID                Priority          Requirement       Acceptance criteria
  ----------------- ----------------- ----------------- --------------------
  AUTH-01           P0                First-time guest  All required fields
                                      enters name,      are validated before
                                      phone number and  OTP initiation.
                                      date of birth.    

  AUTH-02           P0                Phone number is   Guest cannot receive
                                      verified by OTP.  an authenticated
                                                        customer session
                                                        until OTP is
                                                        successfully
                                                        verified.

  AUTH-03           P0                Returning guest   Existing profile is
                                      can authenticate  retrieved after
                                      using phone OTP.  verification;
                                                        duplicate customer
                                                        profiles are not
                                                        created for the same
                                                        normalized phone
                                                        number.

  AUTH-04           P0                OTP expires.      OTP is valid for a
                                                        configurable short
                                                        period; default 5
                                                        minutes.

  AUTH-05           P0                OTP verification  Repeated failures
                                      attempts are      trigger a temporary
                                      rate-limited.     lockout and are
                                                        logged.

  AUTH-06           P0                OTP sending is    Limits apply by
                                      rate-limited.     phone number, IP and
                                                        other abuse signals.

  AUTH-07           P0                Customer can log  Current customer
                                      out.              session is
                                                        invalidated.

  AUTH-08           P0                Customer can view Profile updates are
                                      and update their  authenticated; phone
                                      profile.          changes require
                                                        re-verification.

  AUTH-09           P0                Guest can         Marketing consent is
                                      continue without  optional and is not
                                      promotional       bundled with terms
                                      consent.          acceptance or
                                                        required to order.

  AUTH-10           P1                Customer can      Request is handled
                                      request account   under the documented
                                      deletion or       retention/deletion
                                      deactivation.     policy, subject to
                                                        legal obligations.
  --------------------------------------------------------------------------

**Registration field rules**

-   `name`: required, trimmed, reasonable length limit; reject control
    characters.
-   `phone_number`: required, normalized to E.164 format; validate
    country code.
-   `date_of_birth`: required for the proposed MVP registration flow;
    store as a SQL `DATE`, not a timestamp.
-   `marketing_consent`: separate optional boolean/consent record,
    unchecked by default.
-   Do not infer age or eligibility solely from a client-supplied value.
    Validate date plausibility and apply any age-related policy before
    marketing.

**Product/privacy decision:** Date of birth is personal data. Explain
why it is collected, how it will be used, how long it is retained and
how a guest can request correction/deletion. Collect only the date
precision actually needed. If birthday offers only need month/day,
consider storing month/day or deriving a birthday eligibility record
rather than retaining the full birth year. If full DOB is retained,
restrict staff access and avoid showing it in ordinary order screens.

### 4.3 OTP lifecycle

  -----------------------------------------------------------------------------
  ID                Priority          Requirement             Acceptance
                                                              criteria
  ----------------- ----------------- ----------------------- -----------------
  OTP-01            P0                Generate a              OTP is generated
                                      cryptographically       server-side using
                                      random OTP.             a secure random
                                                              source.

  OTP-02            P0                Store OTP securely.     Store a keyed
                                                              hash/HMAC or
                                                              equivalent
                                                              protected
                                                              verifier, never
                                                              plaintext OTP.

  OTP-03            P0                Enforce expiry and      OTP cannot be
                                      one-time use.           used after expiry
                                                              or after
                                                              successful
                                                              verification.

  OTP-04            P0                Support resend.         Resend
                                                              invalidates or
                                                              supersedes prior
                                                              active OTP
                                                              according to
                                                              policy and
                                                              observes
                                                              cooldown.

  OTP-05            P0                Prevent brute force.    Per-challenge and
                                                              per-phone attempt
                                                              limits, plus
                                                              IP/device
                                                              throttling.

  OTP-06            P0                Record                  Store provider
                                      delivery/verification   reference and
                                      outcomes.               status without
                                                              logging OTP
                                                              secrets.
  -----------------------------------------------------------------------------

Suggested initial configuration (tunable): - OTP length: 6 digits. -
Expiry: 5 minutes. - Resend cooldown: 30--60 seconds. - Maximum
verification attempts per challenge: 5. - Maximum sends per phone:
configurable hourly and daily caps. - Return generic responses that do
not reveal whether a phone number already has an account.

### 4.4 Table activation and sessions

  -----------------------------------------------------------------------------------
  ID                Priority          Requirement                 Acceptance criteria
  ----------------- ----------------- --------------------------- -------------------
  TABLE-01          P0                Waiter can activate an      Activation creates
                                      available table.            a new active table
                                                                  session and key.

  TABLE-02          P0                Activation key is           Key expires after
                                      short-lived and single-use. configurable time,
                                                                  default 5 minutes,
                                                                  and is consumed
                                                                  atomically on
                                                                  successful use.

  TABLE-03          P0                Key is bound to one         A key generated for
                                      restaurant/table/session.   one table cannot
                                                                  activate another
                                                                  table.

  TABLE-04          P0                Guest must be authenticated Unauthenticated
                                      before key submission.      requests are
                                                                  rejected.

  TABLE-05          P0                Multiple guests can join    Each guest has
                                      the same active table       their own customer
                                      session.                    identity/session;
                                                                  orders are
                                                                  associated with the
                                                                  shared table
                                                                  session.

  TABLE-06          P0                Waiter can close a table    Session becomes
                                      session.                    closed and further
                                                                  orders are
                                                                  rejected.

  TABLE-07          P0                Closing invalidates guest   Previously issued
                                      ordering access for that    table-session
                                      session.                    authorization
                                                                  cannot place new
                                                                  orders.

  TABLE-08          P0                Prevent conflicting active  A table cannot have
                                      sessions.                   two active sessions
                                                                  unless an
                                                                  explicitly
                                                                  supported
                                                                  operational
                                                                  override exists.

  TABLE-09          P0                Guest can see the table     Restaurant and
                                      context.                    table are visible
                                                                  before ordering.

  TABLE-10          P1                Waiter can regenerate a     Prior unconsumed
                                      key.                        key is invalidated.
  -----------------------------------------------------------------------------------

Activation keys are not customer authentication credentials. They only
authorize joining a particular table session. Use a separate
authenticated customer session and a separate table-session
membership/authorization.

### 4.5 Menu and availability

  -----------------------------------------------------------------------
  ID                Priority          Requirement       Acceptance
                                                        criteria
  ----------------- ----------------- ----------------- -----------------
  MENU-01           P0                Admin can create, Categories are
                                      edit and archive  ordered and
                                      categories.       scoped to a
                                                        restaurant.

  MENU-02           P0                Admin can create, Item includes
                                      edit and archive  name,
                                      menu items.       description,
                                                        price, image,
                                                        category and
                                                        availability.

  MENU-03           P0                Guest can browse  Only active,
                                      categories and    available items
                                      items.            are orderable.

  MENU-04           P0                Admin can mark    Backend rejects
                                      item unavailable. new orders
                                                        containing
                                                        unavailable
                                                        items.

  MENU-05           P0                Admin can set     Guest menu
                                      item display      respects
                                      order.            configured
                                                        ordering.

  MENU-06           P1                Search and        Guests can
                                      dietary labels.   search/filter by
                                                        supported labels.

  MENU-07           P1                Scheduled         Items can be
                                      availability.     available only
                                                        during configured
                                                        time windows.
  -----------------------------------------------------------------------

### 4.6 Customization engine

  -----------------------------------------------------------------------
  ID                Priority          Requirement       Acceptance
                                                        criteria
  ----------------- ----------------- ----------------- -----------------
  CUST-01           P0                Menu item can     Example: size,
                                      have multiple     crust, toppings.
                                      customization     
                                      groups.           

  CUST-02           P0                Group can be      Required groups
                                      required or       must satisfy
                                      optional.         their minimum
                                                        selection count.

  CUST-03           P0                Group supports    Server validates
                                      minimum and       selected option
                                      maximum selection count.
                                      counts.           

  CUST-04           P0                Options can have  Server calculates
                                      additional        option price from
                                      prices.           database values.

  CUST-05           P0                Options can be    Disabled options
                                      disabled          cannot be
                                      independently.    selected.

  CUST-06           P0                Support           Enforce selection
                                      single-select and constraints
                                      multi-select      server-side.
                                      behavior.         

  CUST-07           P0                Guest can add     Instructions are
                                      item-specific     length-limited
                                      instructions.     and displayed to
                                                        kitchen.

  CUST-08           P0                Order stores      Historical order
                                      customization     is unchanged by
                                      snapshots.        later menu edits.
  -----------------------------------------------------------------------

### 4.7 Cart

  -----------------------------------------------------------------------
  ID                Priority          Requirement       Acceptance
                                                        criteria
  ----------------- ----------------- ----------------- -----------------
  CART-01           P0                Guest can add     Valid item and
                                      configured items  option selections
                                      to cart.          are accepted.

  CART-02           P0                Guest can change  Quantity must be
                                      quantity.         a positive
                                                        integer within
                                                        configured
                                                        limits.

  CART-03           P0                Guest can remove  Removed item no
                                      items.            longer
                                                        contributes to
                                                        total.

  CART-04           P0                Guest can review  Cart shows item,
                                      item              options, quantity
                                      customizations    and estimated
                                      and totals.       price.

  CART-05           P0                Server            Client-supplied
                                      recalculates all  prices/totals are
                                      prices at order   ignored.
                                      submission.       

  CART-06           P1                Persist cart      Cart can be
                                      across refresh.   restored for the
                                                        same
                                                        customer/table
                                                        session.
  -----------------------------------------------------------------------

A cart is a temporary client concept for MVP. The backend order-creation
endpoint is authoritative. If persistent/multi-device carts are added,
model them explicitly rather than treating a client total as trusted.

### 4.8 Orders

  ---------------------------------------------------------------------------
  ID                Priority          Requirement       Acceptance criteria
  ----------------- ----------------- ----------------- ---------------------
  ORDER-01          P0                Guest can submit  Order is created only
                                      an order for      for a valid active
                                      active table      membership/session.
                                      session.          

  ORDER-02          P0                One table session Guests can place
                                      can contain       additional orders
                                      multiple orders.  later.

  ORDER-03          P0                Each order has a  Number is unique
                                      unique            within its
                                      human-readable    restaurant/business
                                      number and        rules.
                                      internal UUID.    

  ORDER-04          P0                Order contains    Historical order
                                      item and          remains correct after
                                      customization     menu edits.
                                      snapshots.        

  ORDER-05          P0                Order total is    Subtotal, tax and
                                      calculated        total are calculated
                                      server-side.      from trusted
                                                        configuration.

  ORDER-06          P0                Order creation is Retried request with
                                      idempotent.       same idempotency key
                                                        does not create a
                                                        duplicate.

  ORDER-07          P0                Guest can view    Guest sees only
                                      their order       authorized order
                                      status.           information.

  ORDER-08          P0                Kitchen can       Only allowed state
                                      accept/reject and transitions are
                                      update status.    accepted.

  ORDER-09          P0                Rejection         Reason is stored and
                                      requires a        visible to
                                      reason.           waiter/guest as
                                                        appropriate.

  ORDER-10          P0                Waiter can mark   Only authorized staff
                                      an order served.  can mark served.

  ORDER-11          P1                Cancellation      Configured
                                      rules.            cancellation window
                                                        and role rules are
                                                        enforced.

  ORDER-12          P1                Tax and service   Restaurant-specific
                                      charge            rules are applied and
                                      configuration.    itemized.
  ---------------------------------------------------------------------------

Suggested order status lifecycle:

`PLACED -> ACCEPTED -> PREPARING -> READY -> SERVED`

Additional terminal/exception statuses: `REJECTED`, `CANCELLED`.

All status transitions must be validated by the backend. Do not permit
arbitrary status updates.

### 4.9 Staff dashboards

**Waiter dashboard --- P0** - Staff login. - Table list and table
status. - Activate table and view activation key. - View orders grouped
by table/session. - View order details and status. - Mark order
served. - Close table session. - See active, occupied and closed tables.

**Kitchen dashboard --- P0** - Staff login with kitchen role. - Live
incoming order feed. - Order details with item snapshots and
customization choices. - Accept/reject order. - Update preparation
status. - Filter by status and age. - Reconnect and recover missed
updates after network interruption.

**Admin dashboard --- P0/P1** - Admin login. - Restaurant profile and
settings. - Table CRUD and QR generation. - Menu/category/item CRUD. -
Customization group/option CRUD. - Staff account and role management. -
Item availability controls. - Basic order history. - P1: promotions,
analytics and customer segmentation.

### 4.10 Real-time updates

  -----------------------------------------------------------------------
  ID                Priority          Requirement       Acceptance
                                                        criteria
  ----------------- ----------------- ----------------- -----------------
  RT-01             P0                Kitchen receives  New order appears
                                      new orders in     without manual
                                      real time.        refresh under
                                                        normal
                                                        connectivity.

  RT-02             P0                Customer receives Authorized
                                      status updates.   customer sees
                                                        current order
                                                        status.

  RT-03             P0                Waiter sees table Dashboard
                                      order changes.    reflects new
                                                        orders and status
                                                        changes.

  RT-04             P0                Reconnect         Client fetches
                                      recovers state.   authoritative
                                                        current state
                                                        after reconnect.

  RT-05             P0                Events are        A client cannot
                                      authorized.       subscribe to
                                                        another
                                                        restaurant's or
                                                        customer's
                                                        private events.
  -----------------------------------------------------------------------

Use WebSockets for live updates, with REST reads as the source of truth
and a polling fallback. Persist business state before broadcasting
events.

### 4.11 Customer promotions and birthday offers

  --------------------------------------------------------------------------------------
  ID                Priority          Requirement         Acceptance criteria
  ----------------- ----------------- ------------------- ------------------------------
  PROMO-01          P0                Store guest date of Valid date is stored using SQL
                                      birth as part of    `DATE`.
                                      registration.       

  PROMO-02          P0                Capture separate    Consent is explicit, optional,
                                      promotional         purpose-specific and unchecked
                                      consent.            by default.

  PROMO-03          P0                Record consent      Store consent purpose,
                                      evidence.           channel, wording/version,
                                                          timestamp and source.

  PROMO-04          P1                Identify            Eligibility is based on
                                      birthday-eligible   birthday and valid marketing
                                      customers.          consent for the selected
                                                          channel.

  PROMO-05          P1                Admin can configure Configure offer, validity
                                      birthday offer.     window, channel and
                                                          eligibility rules.

  PROMO-06          P1                Prevent duplicate   One campaign/customer/year (or
                                      birthday sends.     configured frequency) is
                                                          enforced using a unique
                                                          campaign-send key.

  PROMO-07          P1                Customer can opt    Opt-out is honored for future
                                      out.                promotional messages and
                                                          recorded.

  PROMO-08          P1                Campaign delivery   Store
                                      is auditable.       queued/sent/delivered/failed
                                                          status and provider reference.
  --------------------------------------------------------------------------------------

**Consent UX requirements**

Use a separate, optional checkbox with clear wording, for example:

> I agree to receive promotional messages and birthday offers from
> \[Restaurant Name\] on \[selected channels\]. I can opt out at any
> time.

-   Do not preselect the checkbox.
-   Do not make marketing consent a condition of ordering.
-   If using SMS/WhatsApp/email, collect consent for each channel or
    clearly describe the channels covered.
-   Provide a clear opt-out mechanism in every promotional communication
    where required.
-   Keep transactional messages (OTP and order updates) separate from
    marketing consent.
-   Do not use date of birth for unrelated profiling.
-   Do not expose DOB to waiters or kitchen staff.
-   Define retention, access, correction and deletion processes.
-   Review applicable Indian privacy, telecom, messaging and
    data-protection requirements before launch. Obtain legal review of
    consent language and promotional delivery practices.

------------------------------------------------------------------------

## 5. Non-functional requirements

  -----------------------------------------------------------------------
  Area                                Requirement
  ----------------------------------- -----------------------------------
  Security                            HTTPS everywhere; secure
                                      password/session handling for
                                      staff; short-lived OTP; hashed
                                      activation-key/OTP verifiers;
                                      role-based access control.

  Privacy                             Data minimization, explicit
                                      purpose-specific marketing consent,
                                      restricted DOB access,
                                      retention/deletion policy and audit
                                      trail.

  Availability                        MVP target 99.5% monthly service
                                      availability, excluding planned
                                      maintenance and third-party SMS
                                      outages.

  Performance                         Menu API p95 under 500 ms under
                                      agreed MVP load, excluding image
                                      delivery and third-party
                                      dependencies.

  Order reliability                   No duplicate orders on retried
                                      idempotent submissions; persist
                                      order before acknowledging success.

  Scalability                         Initial architecture supports one
                                      restaurant and can scale to
                                      multiple restaurants by
                                      tenant-scoped data access.

  Accessibility                       Mobile-first responsive UI,
                                      keyboard accessibility and readable
                                      contrast.

  Compatibility                       Current major mobile browsers on
                                      Android and iOS.

  Observability                       Structured logs, metrics, tracing,
                                      error reporting and audit events
                                      for sensitive actions.

  Recovery                            Automated database backups and
                                      tested restore procedure.

  Maintainability                     Modular monolith, migrations,
                                      automated tests and API
                                      documentation.
  -----------------------------------------------------------------------

Suggested MVP load assumption (to validate with the first restaurant):
20--50 tables, up to 150 concurrent guest sessions and short bursts of
order submissions. These are planning assumptions, not guaranteed
capacity targets.

------------------------------------------------------------------------

## 6. System architecture

### 6.1 Architecture decision

Use a **modular monolith** for the MVP. Do not start with microservices
or Kafka. Keep modules separated by domain boundaries so they can be
extracted later if scale or team ownership requires it.

### 6.2 Recommended stack

  -----------------------------------------------------------------------
  Layer                   Technology              Reason
  ----------------------- ----------------------- -----------------------
  Guest/staff frontend    React + TypeScript      Responsive web
                                                  experience and shared
                                                  UI components

  Styling                 Tailwind CSS            Fast, consistent
                                                  responsive UI

  Backend                 Go with Gin (or         Strong concurrency,
                          standard `net/http`)    straightforward APIs
                                                  and maintainable
                                                  backend

  Primary database        PostgreSQL              Relational integrity,
                                                  transactions,
                                                  constraints and
                                                  reporting

  Cache/rate limiting     Redis                   OTP throttling,
                                                  short-lived data,
                                                  optional session/cache
                                                  support

  Real-time               WebSockets              Live kitchen, waiter
                                                  and customer updates

  Images                  S3-compatible object    Menu image storage/CDN
                          storage or Cloudinary   

  OTP provider            SMS provider such as    Phone verification
                          MSG91 or another        
                          approved provider       

  Deployment              Docker; managed         Reproducible deployment
                          app/container hosting   

  Reverse proxy           Nginx or managed        TLS termination/routing
                          ingress                 where needed
  -----------------------------------------------------------------------

### 6.3 Logical components

1.  **Identity module:** customer profile, OTP, customer session.
2.  **Restaurant module:** restaurant settings and tenant context.
3.  **Table module:** tables, QR tokens, activation keys, table sessions
    and memberships.
4.  **Menu module:** categories, items, options, availability and
    pricing.
5.  **Cart/order module:** server-side validation, pricing snapshots,
    order lifecycle.
6.  **Staff module:** staff identities, roles and permissions.
7.  **Kitchen module:** order queue and state transitions.
8.  **Realtime module:** authorized WebSocket subscriptions and event
    fan-out.
9.  **Promotion module:** consent, campaign eligibility and delivery
    tracking (P1).
10. **Notification adapter:** OTP and transactional/promotional provider
    integrations.

### 6.4 High-level flow

``` text
Guest mobile browser
       |
       v
React web application
       |
       v
Go REST API ------------------ Go WebSocket handler
       |                              |
       v                              v
Domain modules                    Authorized events
       |
       +---------- PostgreSQL
       |
       +---------- Redis
       |
       +---------- SMS provider
       |
       +---------- Object storage/CDN

Waiter / Kitchen / Admin web dashboards
       |
       +---------- REST API
       +---------- WebSocket handler
```

### 6.5 Request and event reliability

-   PostgreSQL is the source of truth for orders and statuses.
-   Write the order and its items in one database transaction.
-   Use an idempotency key for order creation.
-   Use a transactional outbox if reliable event publication becomes
    necessary; for a very small first deployment, a simpler post-commit
    event publisher can be used with a reconciliation/polling fallback.
-   Never treat WebSocket delivery as proof that an order was persisted.
-   Clients fetch the current state after reconnecting.

------------------------------------------------------------------------

## 7. API design

Base path: `/api/v1`

All endpoints use JSON unless otherwise specified. Authenticated
endpoints require a customer or staff session. Use consistent error
envelopes.

### 7.1 API conventions

**Success response example**

``` json
{
  "data": {},
  "meta": {}
}
```

**Error response example**

``` json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "The request could not be processed.",
    "details": []
  }
}
```

Use: - UUIDs for internal resource IDs. - ISO 8601 timestamps in UTC. -
E.164 normalized phone numbers. - Integer minor units for money
(e.g. paise), not floating-point values. - Explicit pagination (`limit`,
`cursor`). - `Idempotency-Key` header on order creation. - Versioned
APIs under `/api/v1`.

### 7.2 Public QR/table discovery

#### `GET /public/qr/{qr_token}`

Validates a QR token and returns safe table context.

Response:

``` json
{
  "data": {
    "restaurant": {
      "id": "uuid",
      "name": "Example Restaurant",
      "logo_url": "https://cdn.example.com/logo.png"
    },
    "table": {
      "id": "uuid",
      "display_name": "Table 12"
    },
    "ordering_available": true
  }
}
```

Do not return internal activation secrets or staff information.

### 7.3 Customer registration and OTP

#### `POST /auth/register`

Creates or updates a pending customer registration and initiates OTP
verification.

Request:

``` json
{
  "name": "Aarav Sharma",
  "phone_number": "+919876543210",
  "date_of_birth": "1998-04-12",
  "marketing_consents": [
    {
      "purpose": "PROMOTIONAL_OFFERS",
      "channel": "SMS",
      "granted": true,
      "consent_version": "2026-01"
    }
  ]
}
```

The consent list may be empty or omitted. A missing/false consent must
not block registration. The backend records affirmative consent only
after the user explicitly grants it. For a production implementation,
store the exact consent wording/version shown to the user and the
time/source of the action.

Response:

``` json
{
  "data": {
    "verification_id": "uuid",
    "masked_phone_number": "+91******3210",
    "otp_expires_at": "2026-12-29T06:00:00Z",
    "resend_available_at": "2026-12-29T05:56:00Z"
  }
}
```

Security: - Generic response behavior to reduce account enumeration. -
Rate-limit by phone and IP. - Do not return OTP. - Do not log full DOB,
phone or OTP.

#### `POST /auth/send-otp`

For returning customer login or OTP resend.

Request:

``` json
{
  "phone_number": "+919876543210",
  "purpose": "LOGIN"
}
```

Response:

``` json
{
  "data": {
    "verification_id": "uuid",
    "otp_expires_at": "2026-12-29T06:00:00Z",
    "resend_available_at": "2026-12-29T05:56:00Z"
  }
}
```

#### `POST /auth/verify-otp`

Request:

``` json
{
  "verification_id": "uuid",
  "otp": "123456"
}
```

Response:

``` json
{
  "data": {
    "customer": {
      "id": "uuid",
      "name": "Aarav Sharma",
      "profile_complete": true
    },
    "authenticated": true
  }
}
```

Set a secure, HTTP-only, SameSite cookie for browser sessions, or return
a short-lived token only if the client architecture requires it. If
using cookies, protect state-changing requests against CSRF.

#### `POST /auth/logout`

Invalidates the current session.

#### `GET /customers/me`

Returns the authenticated customer's profile, excluding unnecessary
sensitive fields.

#### `PATCH /customers/me`

Updates permitted profile fields. Phone number changes require a
separate verification flow. Date of birth changes should be auditable
and may require re-verification or support review depending on policy.

### 7.4 Table activation

#### `POST /table-sessions/activate`

Requires customer authentication.

Request:

``` json
{
  "qr_token": "opaque-qr-token",
  "activation_key": "482193"
}
```

Response:

``` json
{
  "data": {
    "table_session_id": "uuid",
    "restaurant_id": "uuid",
    "table": {
      "id": "uuid",
      "display_name": "Table 12"
    },
    "status": "ACTIVE",
    "membership_id": "uuid"
  }
}
```

Backend rules: - Resolve QR token to a valid table and restaurant. -
Confirm table is active and has an open session. - Validate activation
key hash, expiry, attempts, table binding and unused state. - Consume
key atomically. - Create a membership for the authenticated customer. -
If a table session already exists, allow an authorized guest to join
according to restaurant policy. - Return authorization scoped to that
membership/session.

#### `GET /table-sessions/current`

Returns the current guest's active table membership/session, if any.

#### `POST /staff/tables/{table_id}/activate`

Staff-only.

Request:

``` json
{
  "activation_key_ttl_seconds": 300
}
```

Response:

``` json
{
  "data": {
    "table_session_id": "uuid",
    "activation_key": "482193",
    "expires_at": "2026-12-29T06:05:00Z"
  }
}
```

The activation key is shown only to authorized staff at creation time.
Store only a protected verifier. Avoid storing or logging the plaintext
key.

#### `POST /staff/table-sessions/{session_id}/close`

Staff-only. Closes the session and prevents new orders. Define handling
for outstanding orders and settlement before closure.

### 7.5 Menu APIs

#### `GET /restaurants/{restaurant_id}/menu`

Returns available categories and items.

Optional query parameters: - `category_id` - `search` - `available_only`

#### `GET /menu/items/{item_id}`

Returns item details, active customization groups and active options.

Example:

``` json
{
  "data": {
    "id": "uuid",
    "name": "Classic Cheese Burger",
    "description": "Grilled patty with cheese",
    "price_minor": 18000,
    "currency": "INR",
    "customization_groups": [
      {
        "id": "uuid",
        "name": "Size",
        "selection_type": "SINGLE",
        "min_select": 1,
        "max_select": 1,
        "required": true,
        "options": [
          {
            "id": "uuid",
            "name": "Regular",
            "price_delta_minor": 0
          },
          {
            "id": "uuid",
            "name": "Large",
            "price_delta_minor": 5000
          }
        ]
      }
    ]
  }
}
```

### 7.6 Order APIs

#### `POST /orders`

Requires customer authentication and active table membership.

Header:

``` text
Idempotency-Key: <client-generated-unique-value>
```

Request:

``` json
{
  "table_session_id": "uuid",
  "items": [
    {
      "menu_item_id": "uuid",
      "quantity": 2,
      "selected_option_ids": ["uuid", "uuid"],
      "special_instructions": "Less spicy"
    }
  ]
}
```

Response:

``` json
{
  "data": {
    "order_id": "uuid",
    "order_number": "1042",
    "status": "PLACED",
    "currency": "INR",
    "subtotal_minor": 42000,
    "tax_minor": 2100,
    "total_minor": 44100,
    "created_at": "2026-12-29T06:10:00Z"
  }
}
```

Backend must: 1. Authenticate customer. 2. Verify active table
membership and table session. 3. Verify restaurant ownership of every
item and option. 4. Verify current item/option availability. 5. Validate
required/min/max customization constraints. 6. Recalculate prices and
taxes from database configuration. 7. Create order, items and
customization snapshots in one transaction. 8. Store idempotency result.
9. Commit transaction. 10. Publish order-created event after commit.

#### `GET /orders/{order_id}`

Returns an order only if the caller is authorized as the ordering
customer, a member entitled to view it under restaurant policy, or
authorized staff.

#### `GET /customers/me/orders`

Returns the authenticated customer's order history with pagination.

#### `GET /table-sessions/{session_id}/orders`

Returns orders for the active table session to authorized session
members and staff, subject to restaurant privacy policy.

#### `PATCH /staff/orders/{order_id}/status`

Staff-only.

Request:

``` json
{
  "status": "PREPARING",
  "reason": null
}
```

Allowed transitions are enforced server-side. A rejection requires a
reason.

### 7.7 Staff and admin APIs

  ----------------------------------------------------------------------------------------------------------
  Method            Endpoint                                        Purpose           Role
  ----------------- ----------------------------------------------- ----------------- ----------------------
  POST              `/staff/auth/login`                             Staff             Staff
                                                                    authentication    

  GET               `/staff/tables`                                 List tables and   Waiter/Admin
                                                                    statuses          

  POST              `/staff/tables`                                 Create table      Admin

  PATCH             `/staff/tables/{id}`                            Update table      Admin

  POST              `/staff/tables/{id}/qr/regenerate`              Regenerate QR     Admin
                                                                    token             

  GET               `/staff/orders`                                 List/filter       Waiter/Kitchen/Admin
                                                                    orders            

  PATCH             `/staff/orders/{id}/served`                     Mark order served Waiter

  GET               `/admin/menu/categories`                        List categories   Admin

  POST              `/admin/menu/categories`                        Create category   Admin

  PATCH             `/admin/menu/categories/{id}`                   Update category   Admin

  POST              `/admin/menu/items`                             Create menu item  Admin

  PATCH             `/admin/menu/items/{id}`                        Update menu item  Admin

  POST              `/admin/menu/items/{id}/customization-groups`   Add customization Admin
                                                                    group             

  POST              `/admin/customization-groups/{id}/options`      Add option        Admin

  PATCH             `/admin/menu/items/{id}/availability`           Toggle            Admin
                                                                    availability      

  GET               `/admin/staff`                                  List staff        Admin

  POST              `/admin/staff`                                  Create staff user Admin
  ----------------------------------------------------------------------------------------------------------

### 7.8 Promotion APIs (P1)

  -------------------------------------------------------------------------------------------
  Method            Endpoint                             Purpose           Role
  ----------------- ------------------------------------ ----------------- ------------------
  GET               `/admin/customers`                   Search permitted  Admin with
                                                         customer          permission
                                                         fields/segments   

  POST              `/admin/promotions`                  Create campaign   Admin

  GET               `/admin/promotions`                  List campaigns    Admin

  POST              `/admin/promotions/{id}/schedule`    Schedule campaign Admin

  POST              `/customers/me/marketing-consents`   Update consent    Customer
                                                         preferences       

  GET               `/customers/me/marketing-consents`   View preferences  Customer

  POST              `/public/marketing/opt-out`          Process secure    Public,
                                                         opt-out           token-authorized
                                                         link/token        
  -------------------------------------------------------------------------------------------

Do not expose bulk customer DOB exports by default. Campaign processing
should use a restricted service role and return only the minimum
eligibility data needed.

------------------------------------------------------------------------

## 8. Data model and database decisions

### 8.1 Database choice

Use PostgreSQL as the primary database.

Reasons: - Strong relational integrity across restaurants, tables, menu
items, options and orders. - Transactions are important for order
creation, key consumption and session lifecycle. - Unique constraints
prevent duplicate identities and campaign sends. - JSONB is available
for limited flexible metadata, without sacrificing relational
modeling. - Good indexing and reporting support. - Easier to maintain
consistency than a document-first model for this domain.

Use Redis for ephemeral OTP/rate-limit state, cache and optional
short-lived coordination. PostgreSQL remains authoritative for customer
profiles, table sessions, orders, menu data and consent records.

### 8.2 Entity relationship overview

``` mermaid
erDiagram
    RESTAURANTS ||--o{ DINING_TABLES : has
    RESTAURANTS ||--o{ MENU_CATEGORIES : has
    RESTAURANTS ||--o{ CUSTOMERS : records
    RESTAURANTS ||--o{ STAFF_USERS : employs
    DINING_TABLES ||--o{ TABLE_SESSIONS : hosts
    TABLE_SESSIONS ||--o{ TABLE_SESSION_MEMBERS : includes
    CUSTOMERS ||--o{ TABLE_SESSION_MEMBERS : joins
    CUSTOMERS ||--o{ ORDERS : places
    TABLE_SESSIONS ||--o{ ORDERS : contains
    MENU_CATEGORIES ||--o{ MENU_ITEMS : contains
    MENU_ITEMS ||--o{ CUSTOMIZATION_GROUPS : has
    CUSTOMIZATION_GROUPS ||--o{ CUSTOMIZATION_OPTIONS : contains
    ORDERS ||--o{ ORDER_ITEMS : contains
    MENU_ITEMS ||--o{ ORDER_ITEMS : snapshots
    ORDER_ITEMS ||--o{ ORDER_ITEM_OPTIONS : contains
    CUSTOMERS ||--o{ CUSTOMER_CONSENTS : grants
    RESTAURANTS ||--o{ PROMOTIONS : creates
    PROMOTIONS ||--o{ PROMOTION_DELIVERIES : sends
    CUSTOMERS ||--o{ PROMOTION_DELIVERIES : receives
```

### 8.3 Table definitions

The following is a logical schema. Exact SQL types, indexes, foreign-key
delete behavior and migration ordering should be finalized during
implementation.

#### `restaurants`

  Column       Type           Rules
  ------------ -------------- -----------------------------
  id           UUID           PK
  name         VARCHAR(150)   NOT NULL
  slug         VARCHAR(100)   UNIQUE
  phone        VARCHAR(30)    NULL
  address      TEXT           NULL
  currency     CHAR(3)        NOT NULL, default INR
  timezone     VARCHAR(60)    NOT NULL, e.g. Asia/Kolkata
  is_active    BOOLEAN        NOT NULL
  created_at   TIMESTAMPTZ    NOT NULL
  updated_at   TIMESTAMPTZ    NOT NULL

#### `customers`

For a multi-restaurant product, customer identity should be global by
normalized phone number, while restaurant-specific activity and
marketing preferences should be scoped to a restaurant.

  Column              Type           Rules
  ------------------- -------------- -----------------------------------------------
  id                  UUID           PK
  name                VARCHAR(120)   NOT NULL
  phone_e164          VARCHAR(16)    NOT NULL, UNIQUE
  phone_verified_at   TIMESTAMPTZ    NULL until verified
  date_of_birth       DATE           NOT NULL for current registration requirement
  created_at          TIMESTAMPTZ    NOT NULL
  updated_at          TIMESTAMPTZ    NOT NULL
  deleted_at          TIMESTAMPTZ    NULL, if soft deletion is used

DOB access must be restricted at the service/query layer and in admin
permissions. Consider encryption at rest or application-level field
encryption depending on threat model. Avoid including DOB in logs,
analytics events or routine staff payloads.

If customers should be distinct per restaurant rather than global, use a
`restaurant_customers` association table with a unique
`(restaurant_id, customer_id)` key and keep preferences/consents at that
scope. Do not create duplicate customer identities just because a person
visits another restaurant.

#### `otp_challenges`

  Column               Type               Rules
  -------------------- ------------------ ---------------------------------------
  id                   UUID               PK
  phone_e164           VARCHAR(16)        NOT NULL
  purpose              VARCHAR(20)        NOT NULL: REGISTER/LOGIN/PHONE_CHANGE
  verifier_hash        BYTEA or VARCHAR   NOT NULL
  expires_at           TIMESTAMPTZ        NOT NULL
  attempts             SMALLINT           NOT NULL default 0
  max_attempts         SMALLINT           NOT NULL
  consumed_at          TIMESTAMPTZ        NULL
  provider_reference   VARCHAR(150)       NULL
  delivery_status      VARCHAR(20)        NOT NULL
  created_at           TIMESTAMPTZ        NOT NULL

Index on `(phone_e164, created_at DESC)` and expiry/consumption fields
for cleanup. Do not store OTP plaintext. Consider Redis for short-lived
challenge state and abuse counters, but retain enough durable audit
information without storing secrets.

#### `customer_sessions`

  Column         Type               Rules
  -------------- ------------------ ------------------
  id             UUID               PK
  customer_id    UUID               FK customers
  token_hash     BYTEA or VARCHAR   NOT NULL, UNIQUE
  expires_at     TIMESTAMPTZ        NOT NULL
  revoked_at     TIMESTAMPTZ        NULL
  created_at     TIMESTAMPTZ        NOT NULL
  last_seen_at   TIMESTAMPTZ        NULL

Store only a hash of opaque session tokens if using database-backed
sessions. Alternatively use short-lived signed tokens with a revocation
strategy. Browser session cookie must be Secure, HttpOnly and
appropriately SameSite-configured.

#### `dining_tables`

  Column          Type               Rules
  --------------- ------------------ ------------------
  id              UUID               PK
  restaurant_id   UUID               FK restaurants
  table_number    VARCHAR(30)        NOT NULL
  display_name    VARCHAR(60)        NULL
  qr_token_hash   BYTEA or VARCHAR   NOT NULL, UNIQUE
  is_active       BOOLEAN            NOT NULL
  created_at      TIMESTAMPTZ        NOT NULL
  updated_at      TIMESTAMPTZ        NOT NULL

Unique constraint: `(restaurant_id, table_number)`. Store a hash of the
high-entropy QR token; print/display the raw token only when generating
the QR.

#### `table_sessions`

  Column                  Type          Rules
  ----------------------- ------------- --------------------------
  id                      UUID          PK
  restaurant_id           UUID          FK restaurants
  table_id                UUID          FK dining_tables
  status                  VARCHAR(20)   ACTIVE/CLOSED
  activated_by_staff_id   UUID          FK staff_users
  started_at              TIMESTAMPTZ   NOT NULL
  closed_at               TIMESTAMPTZ   NULL
  closed_by_staff_id      UUID          FK staff_users, nullable
  created_at              TIMESTAMPTZ   NOT NULL

Use a partial unique index to allow at most one active session per
table:

``` sql
CREATE UNIQUE INDEX one_active_session_per_table
ON table_sessions(table_id)
WHERE status = 'ACTIVE';
```

#### `table_activation_keys`

  Column                Type               Rules
  --------------------- ------------------ --------------------
  id                    UUID               PK
  table_session_id      UUID               FK table_sessions
  key_hash              BYTEA or VARCHAR   NOT NULL
  expires_at            TIMESTAMPTZ        NOT NULL
  consumed_at           TIMESTAMPTZ        NULL
  failed_attempts       SMALLINT           NOT NULL default 0
  created_by_staff_id   UUID               FK staff_users
  created_at            TIMESTAMPTZ        NOT NULL

Activation key consumption must be atomic. Use a conditional
update/transaction so two concurrent requests cannot consume the same
key. Keep keys short-lived and single-use. A six-digit key has limited
entropy, so strong rate limits and lockouts are mandatory.

#### `table_session_members`

  Column             Type          Rules
  ------------------ ------------- -------------------
  id                 UUID          PK
  table_session_id   UUID          FK table_sessions
  customer_id        UUID          FK customers
  joined_at          TIMESTAMPTZ   NOT NULL
  revoked_at         TIMESTAMPTZ   NULL

Unique active membership constraint should prevent duplicate membership
rows for the same customer/session while allowing historical membership
records.

#### `menu_categories`

  Column          Type           Rules
  --------------- -------------- --------------------
  id              UUID           PK
  restaurant_id   UUID           FK restaurants
  name            VARCHAR(100)   NOT NULL
  display_order   INTEGER        NOT NULL default 0
  is_active       BOOLEAN        NOT NULL
  created_at      TIMESTAMPTZ    NOT NULL
  updated_at      TIMESTAMPTZ    NOT NULL

Unique constraint: `(restaurant_id, name)` where appropriate.

#### `menu_items`

  Column             Type           Rules
  ------------------ -------------- --------------------
  id                 UUID           PK
  restaurant_id      UUID           FK restaurants
  category_id        UUID           FK menu_categories
  name               VARCHAR(150)   NOT NULL
  description        TEXT           NULL
  base_price_minor   BIGINT         NOT NULL, \>= 0
  currency           CHAR(3)        NOT NULL
  image_url          TEXT           NULL
  is_available       BOOLEAN        NOT NULL
  display_order      INTEGER        NOT NULL default 0
  created_at         TIMESTAMPTZ    NOT NULL
  updated_at         TIMESTAMPTZ    NOT NULL
  archived_at        TIMESTAMPTZ    NULL

Store money as integer minor units (paise for INR). Do not use
FLOAT/DOUBLE for prices. Use a single consistent currency per
restaurant/order unless multi-currency is explicitly introduced.

#### `customization_groups`

  Column           Type           Rules
  ---------------- -------------- --------------------
  id               UUID           PK
  menu_item_id     UUID           FK menu_items
  name             VARCHAR(100)   NOT NULL
  selection_type   VARCHAR(10)    SINGLE/MULTIPLE
  min_select       SMALLINT       NOT NULL default 0
  max_select       SMALLINT       NOT NULL
  is_required      BOOLEAN        NOT NULL
  display_order    INTEGER        NOT NULL

Constraint: `min_select >= 0`, `max_select >= min_select`. Required
should be consistent with `min_select > 0`; either derive required from
minimum or validate both fields to avoid conflicting configuration.

#### `customization_options`

  Column              Type           Rules
  ------------------- -------------- -------------------------
  id                  UUID           PK
  group_id            UUID           FK customization_groups
  name                VARCHAR(100)   NOT NULL
  price_delta_minor   BIGINT         NOT NULL default 0
  is_available        BOOLEAN        NOT NULL
  display_order       INTEGER        NOT NULL default 0

#### `orders`

  Column                 Type                Rules
  ---------------------- ------------------- --------------------
  id                     UUID                PK
  restaurant_id          UUID                FK restaurants
  table_session_id       UUID                FK table_sessions
  customer_id            UUID                FK customers
  order_number           BIGINT or VARCHAR   NOT NULL
  status                 VARCHAR(20)         NOT NULL
  currency               CHAR(3)             NOT NULL
  subtotal_minor         BIGINT              NOT NULL
  tax_minor              BIGINT              NOT NULL
  service_charge_minor   BIGINT              NOT NULL default 0
  discount_minor         BIGINT              NOT NULL default 0
  total_minor            BIGINT              NOT NULL
  idempotency_key        VARCHAR(100)        NOT NULL
  special_instructions   TEXT                NULL
  created_at             TIMESTAMPTZ         NOT NULL
  updated_at             TIMESTAMPTZ         NOT NULL

Unique constraints: - `(restaurant_id, order_number)` -
`(customer_id, idempotency_key)` or a dedicated idempotency table with
endpoint/scope and response snapshot.

Store the ordering customer explicitly even though the order is also
attached to a shared table session.

#### `order_items`

  ---------------------------------------------------------------------------
  Column                      Type                    Rules
  --------------------------- ----------------------- -----------------------
  id                          UUID                    PK

  order_id                    UUID                    FK orders

  menu_item_id                UUID                    Nullable FK menu_items
                                                      for historical
                                                      retention

  item_name_snapshot          VARCHAR(150)            NOT NULL

  quantity                    INTEGER                 NOT NULL, \> 0

  base_unit_price_minor       BIGINT                  NOT NULL

  customization_total_minor   BIGINT                  NOT NULL

  final_unit_price_minor      BIGINT                  NOT NULL

  line_total_minor            BIGINT                  NOT NULL

  special_instructions        TEXT                    NULL
  ---------------------------------------------------------------------------

#### `order_item_options`

  Column                       Type           Rules
  ---------------------------- -------------- -----------------------------------
  id                           UUID           PK
  order_item_id                UUID           FK order_items
  option_id                    UUID           Nullable FK customization_options
  group_name_snapshot          VARCHAR(100)   NOT NULL
  option_name_snapshot         VARCHAR(100)   NOT NULL
  price_delta_minor_snapshot   BIGINT         NOT NULL

Snapshot names and prices so order history remains stable when menu data
changes.

#### `order_status_history`

  Column                   Type          Rules
  ------------------------ ------------- -------------------------
  id                       UUID          PK
  order_id                 UUID          FK orders
  from_status              VARCHAR(20)   NULL
  to_status                VARCHAR(20)   NOT NULL
  changed_by_staff_id      UUID          Nullable FK staff_users
  changed_by_customer_id   UUID          Nullable FK customers
  reason                   TEXT          NULL
  created_at               TIMESTAMPTZ   NOT NULL

#### `staff_users`

  Column                 Type           Rules
  ---------------------- -------------- ---------------------------
  id                     UUID           PK
  restaurant_id          UUID           FK restaurants
  name                   VARCHAR(120)   NOT NULL
  phone_e164             VARCHAR(16)    NOT NULL
  role                   VARCHAR(20)    WAITER/KITCHEN/ADMIN
  credential_reference   VARCHAR(255)   Depends on auth mechanism
  is_active              BOOLEAN        NOT NULL
  created_at             TIMESTAMPTZ    NOT NULL

Unique constraint should be scoped appropriately,
e.g. `(restaurant_id, phone_e164)`.

#### `customer_consents`

  Column                  Type          Rules
  ----------------------- ------------- ------------------------------
  id                      UUID          PK
  customer_id             UUID          FK customers
  restaurant_id           UUID          FK restaurants
  purpose                 VARCHAR(40)   e.g. PROMOTIONAL_OFFERS
  channel                 VARCHAR(20)   SMS/WHATSAPP/EMAIL
  status                  VARCHAR(10)   GRANTED/WITHDRAWN
  consent_text_version    VARCHAR(50)   NOT NULL
  consent_text_snapshot   TEXT          NOT NULL
  source                  VARCHAR(30)   REGISTRATION/PROFILE/OPT_OUT
  captured_at             TIMESTAMPTZ   NOT NULL
  withdrawn_at            TIMESTAMPTZ   NULL

Keep a history of consent grants and withdrawals; do not overwrite the
only record of a previous choice. Effective consent is the latest valid
status for the restaurant, purpose and channel. Consent must be
restaurant-specific if each restaurant independently sends promotions.

#### `promotions` (P1)

  Column                 Type           Rules
  ---------------------- -------------- ----------------
  id                     UUID           PK
  restaurant_id          UUID           FK restaurants
  name                   VARCHAR(150)   NOT NULL
  purpose                VARCHAR(40)    NOT NULL
  channel                VARCHAR(20)    NOT NULL
  offer_description      TEXT           NOT NULL
  starts_at              TIMESTAMPTZ    NOT NULL
  ends_at                TIMESTAMPTZ    NOT NULL
  birthday_window_days   SMALLINT       NULL
  is_active              BOOLEAN        NOT NULL
  created_at             TIMESTAMPTZ    NOT NULL

#### `promotion_deliveries` (P1)

  Column               Type           Rules
  -------------------- -------------- -----------------------------------------
  id                   UUID           PK
  promotion_id         UUID           FK promotions
  customer_id          UUID           FK customers
  channel              VARCHAR(20)    NOT NULL
  status               VARCHAR(20)    QUEUED/SENT/DELIVERED/FAILED/SUPPRESSED
  provider_reference   VARCHAR(150)   NULL
  scheduled_at         TIMESTAMPTZ    NULL
  sent_at              TIMESTAMPTZ    NULL
  created_at           TIMESTAMPTZ    NOT NULL

Unique constraint such as `(promotion_id, customer_id, channel)`
prevents duplicate sends for the same campaign. For recurring annual
birthday campaigns, use a campaign occurrence/year key as part of the
uniqueness scope.

### 8.4 Indexing strategy

Create indexes based on query patterns, including:

-   `customers(phone_e164)` unique.
-   `dining_tables(restaurant_id, table_number)` unique.
-   `dining_tables(qr_token_hash)` unique.
-   Partial unique index on active table session per table.
-   `table_session_members(table_session_id, customer_id)`.
-   `orders(restaurant_id, created_at DESC)`.
-   `orders(table_session_id, created_at DESC)`.
-   `orders(customer_id, created_at DESC)`.
-   `orders(status, created_at)` for kitchen queue.
-   `order_items(order_id)`.
-   `menu_items(restaurant_id, category_id, is_available, display_order)`.
-   `customer_consents(customer_id, restaurant_id, purpose, channel, captured_at DESC)`.
-   `promotion_deliveries(promotion_id, status)`.

Avoid indexing every column. Validate indexes with real query plans and
representative data.

### 8.5 Transaction and concurrency decisions

**Order creation transaction** - Validate customer membership and active
table session. - Read current item and option prices/availability. -
Calculate totals. - Insert order and order items/options. - Insert
initial status history. - Store idempotency result. - Commit. - Publish
event after commit.

**Activation key transaction** - Lock or conditionally update the
matching unconsumed key. - Verify it has not expired and attempts are
within limits. - Mark it consumed exactly once. - Insert table
membership. - Commit.

**Table closure** - Lock active table session. - Validate operational
rules for outstanding orders/settlement. - Mark session closed. -
Revoke/expire memberships and session authorizations. - Commit.

### 8.6 Tenant isolation

Every restaurant-owned entity must carry `restaurant_id` directly or be
reachable through a parent that is checked consistently. Backend
authorization must scope every query to the authenticated staff
restaurant or resolved guest restaurant/table session.

For stronger defense in depth, consider PostgreSQL Row-Level Security
after the application-level tenant model is stable. Never rely only on a
frontend-supplied `restaurant_id`.

------------------------------------------------------------------------

## 9. Security, privacy and compliance

### 9.1 Authentication and authorization

-   Use secure random OTPs, activation keys, QR tokens and session
    tokens.
-   Store OTP and activation-key verifiers, not plaintext values.
-   Rate-limit OTP send/verify and activation attempts.
-   Use short-lived sessions and revocation.
-   Require staff role checks on every staff endpoint.
-   Apply CSRF protection if cookie-based authentication is used.
-   Validate input and enforce request size limits.
-   Prevent IDOR by checking ownership and tenant scope for every
    resource.
-   Keep secrets in a secret manager/environment configuration, not
    source control.

### 9.2 Personal data handling

The product collects name, phone number and DOB. Treat these as personal
data.

-   Provide a clear privacy notice at collection.
-   Explain the service purpose for phone verification and ordering.
-   Explain the separate purpose of DOB collection and birthday offers.
-   Collect separate, optional marketing consent.
-   Separate transactional notifications from marketing.
-   Restrict DOB access to the minimum set of services/roles.
-   Mask phone numbers in staff views unless full number is
    operationally necessary.
-   Do not put personal data in URLs, analytics events or logs.
-   Define retention periods for customer profiles, OTP records, orders
    and consent evidence.
-   Provide a process for correction, withdrawal of consent and deletion
    requests.
-   Use data processing agreements and access controls for SMS/WhatsApp
    providers.
-   Review applicable Indian privacy and telecom rules before production
    launch.

**Data minimization decision:** If the only reason for collecting DOB is
an annual birthday offer, evaluate whether full DOB is necessary. Month
and day may be sufficient for the campaign. If full DOB remains a
product requirement, make the reason explicit and protect it as
sensitive personal information in the application's access model.

### 9.3 Audit logging

Record: - Staff login and failed login attempts. - Table activation and
closure. - Activation key generation and consumption (never the
plaintext key). - Menu price and availability changes. - Order status
transitions. - Customer marketing consent grant/withdrawal. - Promotion
creation and delivery actions. - Admin/staff role changes.

Audit records should be append-only for normal application roles and
should not contain OTPs, session tokens or unnecessary personal data.

------------------------------------------------------------------------

## 10. UI and page requirements

### 10.1 Guest pages

1.  QR landing/restaurant table context.
2.  Registration: name, phone number, date of birth and optional
    marketing consent.
3.  OTP verification with resend timer and error states.
4.  Table activation key entry.
5.  Menu home with categories and search (search can be P1).
6.  Menu item detail/customization.
7.  Cart.
8.  Order confirmation.
9.  Order tracking.
10. Customer profile and marketing preferences.
11. Order history.

### 10.2 Waiter pages

1.  Staff login.
2.  Table overview with available/active/closed states.
3.  Activate table and reveal activation key.
4.  Table order list.
5.  Order detail.
6.  Mark served.
7.  Close table confirmation.

### 10.3 Kitchen pages

1.  Staff login.
2.  New order queue.
3.  Preparing queue.
4.  Ready queue.
5.  Order detail and status actions.

### 10.4 Admin pages

1.  Admin login.
2.  Restaurant settings.
3.  Table management and QR generation.
4.  Category management.
5.  Menu item management.
6.  Customization group/option management.
7.  Staff management.
8.  Order history.
9.  Promotion and consent reporting (P1).

------------------------------------------------------------------------

## 11. Error handling and edge cases

  -----------------------------------------------------------------------
  Scenario                            Expected behavior
  ----------------------------------- -----------------------------------
  QR token invalid/revoked            Show an unavailable/invalid QR
                                      message and provide staff
                                      assistance guidance.

  Restaurant not accepting orders     Show restaurant unavailable state;
                                      do not allow activation/order.

  OTP expired                         Ask guest to request a new OTP.

  OTP incorrect                       Show generic error; increment
                                      attempts; lock after configured
                                      threshold.

  OTP provider unavailable            Show retryable error; do not mark
                                      phone verified.

  Guest refreshes during OTP          Preserve QR context and
                                      verification state safely.

  Activation key expired              Ask guest to request a fresh key
                                      from waiter.

  Activation key already used         Reject reuse; allow the intended
                                      customer to retry only through a
                                      new valid key/session policy.

  Wrong table key                     Reject without revealing which
                                      table the key belongs to.

  Two guests join same table          Add separate memberships to the
                                      same active table session.

  Table closed during cart            Reject order submission and explain
                                      that the table session is closed.

  Item becomes unavailable in cart    Reject affected item and return
                                      updated availability/pricing
                                      information.

  Price changes before order          Recalculate and return updated
  submission                          total; require customer
                                      confirmation if price changed
                                      materially.

  Duplicate order request             Return original idempotent result;
                                      do not create another order.

  Kitchen WebSocket disconnects       Reconnect and fetch orders since
                                      last known cursor/time.

  Customer WebSocket disconnects      Re-fetch order status on reconnect.

  Guest withdraws marketing consent   Suppress future promotional sends
                                      for that restaurant/channel.

  Birthday campaign runs twice        Unique campaign occurrence/customer
                                      constraint prevents duplicate send.

  Customer requests profile deletion  Apply retention/legal hold policy
                                      and delete or anonymize eligible
                                      data.
  -----------------------------------------------------------------------

------------------------------------------------------------------------

## 12. Incremental MVP implementation roadmap

### 12.1 Delivery strategy

The product must be built as a sequence of small, independently testable increments. The objective is to reach a reliable end-to-end restaurant ordering workflow before implementing promotions, analytics or other enhancements.

**Implementation principles**

1. Build one vertical slice at a time. A slice should include the necessary UI, API, database changes and tests.
2. Keep the application deployable after every phase. Do not accumulate several weeks of unintegrated code.
3. Use a modular monolith. Do not introduce microservices, Kafka, Kubernetes or complex infrastructure for the MVP.
4. Treat PostgreSQL as the source of truth. Redis is optional until rate limiting or short-lived coordination requires it.
5. Enforce authorization and tenant scoping in backend services, never only in the frontend.
6. Do not implement real-time delivery before reliable REST reads and writes work. Start with polling; add WebSockets as an enhancement.
7. Do not add payments, promotions or birthday campaign automation to the first pilot.
8. Use migrations for every schema change. Never rely on manually editing a production database.
9. Each phase ends with a demonstrable working product increment and passing automated tests.
10. Security requirements apply from the first commit. A phase cannot pass if its security checks fail.

### 12.2 Phase overview

| Phase | Name | Main outcome | Priority |
|---|---|---|---|
| 0 | Project foundation | Reproducible local development, CI, secure configuration and application skeleton | P0 |
| 1 | Restaurant, staff and tables | Staff can sign in, create tables and generate working QR codes | P0 |
| 2 | Guest identity and table admission | Guest verifies phone and joins a waiter-activated table | P0 |
| 3 | Menu management and guest menu | Admin manages menu; guest can browse and customize items | P0 |
| 4 | Cart and reliable order placement | Guest can submit an order once with server-calculated pricing | P0 |
| 5 | Waiter and kitchen operations | Staff can process an order through its lifecycle | P0 |
| 6 | Live updates and operational polish | Dashboards update reliably and recover after reconnect | P0 |
| 7 | Security hardening and pilot launch | One restaurant can safely operate the complete workflow | P0 |
| 8 | Promotions and growth features | Consent-aware birthday offers, analytics and enhancements | P1 |

The first complete product milestone is reached at the end of **Phase 5**: a guest can scan a table QR, authenticate, join an active table, browse the menu, place an order, and have restaurant staff process it. Phases 6–7 make that workflow reliable and suitable for a controlled pilot.

---

### 12.3 Phase 0 — Project foundation

**Goal:** Establish a clean, secure, reproducible codebase before implementing product features.

**Build steps**

0.1. Create the repository and agree on the project structure.

0.2. Create the frontend application using React + TypeScript, with mobile-first routing and shared UI components.

0.3. Create the Go backend using the selected HTTP framework or standard `net/http`.

0.4. Add PostgreSQL connection management and a migration tool. Add a health-check endpoint.

0.5. Add environment-based configuration validation. The application must fail safely at startup if required production configuration is missing.

0.6. Add Docker Compose for local development with the application and PostgreSQL. Add Redis only when a later phase needs it.

0.7. Add formatting, linting, unit-test commands and a CI workflow that runs on every pull request.

0.8. Add structured logging, request IDs, centralized error responses and graceful shutdown.

0.9. Add a minimal frontend-to-backend health check and a documented local setup process.

**Deliverables**

- Repository with separate frontend and backend directories.
- Working local development environment.
- Database connection and first migration.
- `/health/live` and `/health/ready` endpoints.
- CI pipeline that runs formatting, linting and tests.
- `.env.example` containing variable names and safe placeholders only.
- README with setup, test and run instructions.

**Acceptance criteria**

- A new developer can run the application locally using documented commands.
- Backend can connect to PostgreSQL and apply migrations.
- CI passes on a clean checkout.
- No secrets are committed.
- Health endpoints do not expose environment variables, credentials or infrastructure details.

**Security gate**

- Add `.gitignore` for local environment files, build output and private keys.
- Validate configuration at startup; do not use insecure production defaults.
- Do not expose database ports publicly in deployment configuration.
- Use parameterized SQL through the selected database library.
- Set request body size limits and sensible server timeouts.
- Return generic external errors; keep detailed diagnostics in protected logs.
- Ensure logs do not record authorization headers, cookies, OTPs or secrets.

**Do not build yet:** OTP, QR activation, menu management, orders, WebSockets, promotions or payments.

---

### 12.4 Phase 1 — Restaurant, staff and table management

**Goal:** A restaurant administrator can configure a restaurant, create staff accounts and tables, and print a QR code for each table.

**Build steps**

1.1. Create the initial restaurant record through a controlled seed command or one-time bootstrap process. Do not expose an unauthenticated public restaurant-creation endpoint.

1.2. Implement staff identity and login. Use a secure password-hashing algorithm such as Argon2id or bcrypt with appropriate parameters.

1.3. Implement staff sessions using secure, HTTP-only cookies. Add CSRF protection for cookie-authenticated state-changing requests.

1.4. Implement role-based access checks for `ADMIN`, `WAITER` and `KITCHEN`.

1.5. Add restaurant-scoped staff authorization. Every staff identity must belong to a restaurant.

1.6. Implement table create, list, update, deactivate and view operations.

1.7. Generate a cryptographically random opaque QR token for each table. Store only a hash of the token.

1.8. Implement public QR lookup that returns only safe restaurant and table display information.

1.9. Add a QR download/print view. Regenerating a QR token must invalidate the previous token.

**Deliverables**

- Staff login/logout and session handling.
- Admin-only restaurant/table management.
- Role-aware staff route protection.
- QR generation and public QR lookup.
- Seed/bootstrap instructions for the first restaurant and admin.

**Acceptance criteria**

- Admin can create a table and obtain its QR code.
- Scanning the QR opens the correct restaurant and table context.
- Invalid, disabled and revoked QR tokens are rejected.
- Waiter and kitchen users cannot access admin-only operations.
- Staff from one restaurant cannot access another restaurant's records.
- Logging out invalidates the staff session.

**Security gate**

- Hash staff passwords using a suitable password-hashing algorithm; never encrypt or store plaintext passwords.
- Use secure cookie attributes: `HttpOnly`, `Secure` in production and an appropriate `SameSite` policy.
- Protect cookie-authenticated mutations against CSRF.
- Rate-limit staff login and return generic authentication errors.
- Check both role and `restaurant_id` on every staff resource operation.
- Use unguessable QR tokens; QR possession alone must not authorize ordering.
- Never expose raw QR tokens again after the initial generation response unless regeneration is explicitly requested.
- Audit staff login failures, table changes and QR regeneration without logging secrets.

---

### 12.5 Phase 2 — Guest identity and table admission

**Goal:** A guest can scan a QR, verify their phone number, establish a customer session and join a table only with a valid waiter-issued activation key.

**Build steps**

2.1. Implement the QR landing page and retain the scanned QR context through registration and OTP verification.

2.2. Implement customer registration fields: name, normalized phone number and date of birth, following the privacy decision in Section 15.

2.3. Define an OTP provider interface. Implement a local development provider that is only enabled in local/test environments, and a production SMS provider adapter.

2.4. Implement OTP generation, protected verifier storage, expiry, one-time use, resend cooldown and attempt limits.

2.5. Implement phone verification and customer session creation. Returning users should be looked up by normalized phone number after successful verification.

2.6. Implement customer logout and a `GET /customers/me` endpoint.

2.7. Implement waiter table activation. Activating an available table creates an active table session and a short-lived activation key.

2.8. Implement activation-key verification and atomic single-use consumption.

2.9. Implement table-session membership so multiple authenticated customers can join the same active table session.

2.10. Implement the current table-session endpoint and a clear guest screen for invalid, expired or already-used keys.

**Deliverables**

- Guest registration and OTP screens.
- OTP provider interface and local test adapter.
- Customer session management.
- Waiter table activation and activation-key display.
- Guest table admission and membership.
- Rate limits and audit events for authentication and activation.

**Acceptance criteria**

- A first-time guest can register, verify OTP and join the scanned table using a valid key.
- A returning guest can log in without creating a duplicate customer profile.
- Expired, incorrect, reused or wrong-table activation keys are rejected.
- Two guests can join the same active table session using separately issued keys.
- An unauthenticated guest cannot join a table or call protected customer endpoints.
- Closing or revoking a session prevents further admission and ordering.

**Security gate**

- OTP is generated server-side using a cryptographically secure random source.
- Store only an HMAC/keyed verifier or equivalent protected OTP verifier; never plaintext OTP.
- OTP expires after the configured short TTL, defaults to five minutes, and is single-use.
- Enforce per-challenge, per-phone and per-IP send/verification limits; apply cooldown and lockout.
- Use generic responses that do not reveal whether a phone number already has an account.
- Activation keys are bound to one restaurant, table and table session; store only a protected verifier.
- Consume activation keys atomically inside a transaction or conditional update.
- Limit activation-key attempts because a short numeric key has limited entropy.
- Customer sessions are opaque, revocable and stored safely; do not put them in localStorage.
- Do not log OTPs, activation keys, session tokens, full DOB or full phone numbers.
- Marketing consent remains optional and unchecked by default.

**Manual test scenario**

1. Admin creates Table 1.
2. Waiter activates Table 1 and receives a key.
3. Guest A scans Table 1 QR, verifies phone and enters the key.
4. Guest B repeats with a separately issued key.
5. Both guests are members of the same active table session.
6. A guest scans a different table QR and attempts to use Table 1's key; the request is rejected.

---

### 12.6 Phase 3 — Menu management and guest menu

**Goal:** Admin can manage the menu and guests can browse available items and configure valid customizations.

**Build steps**

3.1. Implement restaurant-scoped menu categories with create, update, reorder and archive operations.

3.2. Implement menu items with name, description, base price, image URL, category and availability.

3.3. Implement customization groups and options, including single/multiple selection, minimum/maximum selection and price deltas.

3.4. Add backend validation for all menu relationships and customization constraints.

3.5. Build admin menu screens. Start with text and price management; add image upload only after the basic workflow works.

3.6. Build the guest menu page using the restaurant context from the active table session.

3.7. Build the item detail/customization UI.

3.8. Add a server-side item detail endpoint and a restaurant-scoped menu endpoint.

3.9. Ensure unavailable items/options are visibly disabled and rejected by the backend if submitted.

**Deliverables**

- Admin category and item management.
- Customization group/option management.
- Guest menu and item detail pages.
- Server-side menu validation.
- Seed data for a realistic demo menu.

**Acceptance criteria**

- Admin can create a category, item and customization group.
- Guest sees only active categories and available items for the correct restaurant.
- Required customization groups cannot be skipped.
- Minimum/maximum selection constraints are enforced by the backend.
- Option price deltas are included in the displayed estimate.
- An item or option made unavailable cannot be newly ordered.
- Menu data from another restaurant cannot be accessed by changing an ID in the URL.

**Security gate**

- Every menu mutation requires an authenticated admin from the owning restaurant.
- Enforce tenant ownership for categories, items, groups and options in backend queries and writes.
- Validate all IDs against the restaurant context; do not trust client-supplied `restaurant_id`.
- Validate image URLs or use controlled object storage; do not accept arbitrary executable content.
- Validate text lengths, numeric price bounds and selection constraints.
- Escape user-generated text when rendering; do not inject HTML.
- Use integer minor units for all money values. Never use floating-point arithmetic for prices.

---

### 12.7 Phase 4 — Cart and reliable order placement

**Goal:** A guest can add configured items to a cart and place a durable order with correct server-calculated pricing.

**Build steps**

4.1. Implement the cart UI in the frontend. For the first release, keep it client-side and treat it as an untrusted draft.

4.2. Implement an order preview/validation endpoint if needed to return authoritative current prices before submission.

4.3. Implement `POST /orders` requiring customer authentication and active table-session membership.

4.4. Validate each menu item, option, quantity and customization rule again at order submission time.

4.5. Calculate base price, customization totals, subtotal, tax and final total on the server using restaurant configuration.

4.6. Create the order, order items and option snapshots in a single database transaction.

4.7. Add an idempotency key and persist the result so network retries do not create duplicate orders.

4.8. Add order number generation scoped to the restaurant.

4.9. Implement guest order confirmation, order detail and order history reads with authorization.

4.10. Add order status history and the initial `PLACED` state.

**Deliverables**

- Guest cart and checkout/review screen.
- Authoritative backend price calculation.
- Order and order-item snapshots.
- Idempotent order creation.
- Guest order confirmation and order detail.
- Database constraints and integration tests for duplicate submissions.

**Acceptance criteria**

- Guest can add, edit quantity and remove items from the cart.
- Guest can submit a valid order only while an active table membership exists.
- Backend rejects unavailable items, invalid options and invalid quantities.
- Client-supplied prices and totals are ignored.
- Order item names, option names and prices remain unchanged if the menu is edited later.
- Retrying the same request with the same idempotency key returns the original result and does not create a second order.
- A guest cannot retrieve another guest's order unless the configured table policy explicitly allows it.

**Security and reliability gate**

- Recheck customer identity, table membership, table-session status and restaurant ownership inside the order transaction.
- Recalculate every price from trusted database values.
- Use parameterized SQL and transaction boundaries.
- Enforce quantity, note length and request-size limits.
- Enforce idempotency with a database uniqueness constraint, not an in-memory map.
- Avoid race conditions when an item becomes unavailable during checkout.
- Do not acknowledge order success until the database transaction commits.
- Do not expose internal database errors or other customers' personal data.
- Audit order creation and administrative price changes.

**First end-to-end product demonstration**

A guest scans a table QR, verifies their phone, joins an active table, browses the menu, configures an item, adds it to the cart and places an order. The guest receives a persistent order number and can refresh the page without losing the order.

---

### 12.8 Phase 5 — Waiter and kitchen operations

**Goal:** Restaurant staff can see and process persisted orders through a controlled order lifecycle.

**Build steps**

5.1. Implement staff order listing with filters by table, status and creation time.

5.2. Implement the kitchen dashboard with a clear incoming-order queue.

5.3. Implement the waiter dashboard with tables, active sessions and associated orders.

5.4. Implement the backend order state machine. Initially allow only:
`PLACED -> ACCEPTED -> PREPARING -> READY -> SERVED`.
Allow `REJECTED` from the appropriate pre-preparation state and require a reason.

5.5. Implement role-specific status transition endpoints. Kitchen staff can accept/reject and update preparation; waiters can mark served and close tables.

5.6. Persist every transition in `order_status_history`.

5.7. Implement table closure rules. Do not close a table while outstanding orders remain unless an explicitly defined override is used.

5.8. Add polling-based dashboard refresh as the first reliable update mechanism.

**Deliverables**

- Kitchen order queue and order detail.
- Waiter table/order dashboard.
- Backend state transition service.
- Status history and rejection reason.
- Table close workflow and outstanding-order protection.
- Polling refresh and empty/error/loading states.

**Acceptance criteria**

- A new order appears in the kitchen dashboard after refresh/polling.
- Kitchen can accept, reject with a reason, and update preparation status.
- Waiter can see table orders and mark ready orders served.
- Invalid status transitions are rejected by the backend.
- A closed table session cannot accept new orders.
- Table closure is blocked or explicitly handled when active orders remain.
- Refreshing a dashboard does not lose persisted order state.

**Security gate**

- Every staff endpoint checks authentication, role, restaurant scope and resource ownership.
- Kitchen users cannot manage menu, staff or restaurant settings.
- Waiters cannot perform admin-only actions.
- Guests cannot call staff status endpoints.
- Validate state transitions server-side; never trust a status value just because it came from a staff UI.
- Require a reason for rejection and record the actor and timestamp.
- Prevent IDOR by authorizing every order and table lookup.
- Audit all order status transitions and table closures.

---

### 12.9 Phase 6 — Live updates and recovery

**Goal:** Reduce manual refreshes while keeping REST and PostgreSQL as the source of truth.

**Build steps**

6.1. Keep polling available as a fallback.

6.2. Define a small, versioned event contract for `order.created`, `order.status_changed` and `table.session_closed`.

6.3. Implement authenticated WebSocket connections for staff and customer clients.

6.4. Authorize subscriptions server-side. A client can subscribe only to the restaurant, order or table session it is allowed to access.

6.5. Publish events only after the related database transaction commits.

6.6. On reconnect, refetch authoritative orders/status from REST rather than assuming no events were missed.

6.7. Add connection lifecycle handling, heartbeat, reconnect backoff and duplicate-event tolerance.

6.8. If reliable event delivery becomes necessary, introduce a transactional outbox. Do not add Kafka for the MVP.

**Deliverables**

- WebSocket event handler.
- Authorized subscription logic.
- Event contracts and frontend listeners.
- Reconnect and REST reconciliation.
- Polling fallback.

**Acceptance criteria**

- New orders appear without manual refresh under normal connectivity.
- Status changes appear on the correct waiter, kitchen and guest screens.
- A disconnected client catches up after reconnect.
- Unauthorized clients cannot subscribe to another restaurant's events.
- REST endpoints still provide the correct state if WebSockets are unavailable.

**Security gate**

- Authenticate WebSocket handshakes.
- Authorize every subscription and revalidate access when sessions close or are revoked.
- Do not accept a client-supplied restaurant ID as proof of access.
- Validate message size and event types; do not expose arbitrary server-side message handling.
- Apply connection limits and rate limits.
- Never broadcast OTPs, activation keys, session tokens or unnecessary personal data.
- Treat WebSocket events as notifications, not authorization or proof of persistence.

---

### 12.10 Phase 7 — Security hardening and controlled pilot

**Goal:** Prepare the completed ordering workflow for a real restaurant pilot.

**Build steps**

7.1. Review all API routes and create an endpoint-to-role authorization matrix.

7.2. Run cross-restaurant isolation tests for every resource type.

7.3. Run abuse tests for OTP, staff login, activation keys and order creation.

7.4. Review cookies, CSRF, CORS, security headers, TLS and secret management.

7.5. Review privacy notice, DOB purpose, retention, correction/deletion process and marketing consent wording.

7.6. Add audit-log review, structured operational metrics and error reporting.

7.7. Configure automated database backups and perform a restore drill.

7.8. Configure production deployment, migrations, rollback procedure and environment separation.

7.9. Run mobile end-to-end tests on supported Android and iOS browsers.

7.10. Conduct a restaurant staff walkthrough and record operational issues before expanding rollout.

**Deliverables**

- Security review checklist and test results.
- Production environment and deployment instructions.
- Backup/restore evidence.
- Monitoring and alerting for critical failures.
- Privacy and retention documentation.
- Pilot runbook and rollback procedure.

**Acceptance criteria**

- All P0 functional and security tests pass.
- No unresolved critical or high-severity security issues remain.
- Cross-tenant access tests pass.
- Database restore has been demonstrated in a non-production environment.
- OTP provider failure has a clear user-facing fallback and operational alert.
- Restaurant staff can operate the full workflow without developer intervention.
- A pilot restaurant can complete multiple table sessions and orders.

**Pilot rollout**

- Start with one restaurant and a small number of tables.
- Use test orders and staff training before enabling live customer use.
- Monitor OTP delivery, order creation failures, duplicate orders, kitchen acknowledgement time and table closure issues.
- Keep a manual ordering fallback available during the pilot.
- Expand only after reviewing real usage and operational feedback.

---

### 12.11 Phase 8 — Promotions and post-MVP enhancements

This phase is intentionally excluded from the first working product.

**Build steps**

8.1. Build customer consent preference and history screens.

8.2. Implement consent records with purpose, channel, wording/version, timestamp and source.

8.3. Implement birthday eligibility based on the minimum DOB precision actually required.

8.4. Build admin campaign creation and scheduling.

8.5. Integrate approved messaging providers and delivery status callbacks.

8.6. Add opt-out handling, duplicate-send prevention and campaign audit reporting.

8.7. Add basic analytics only after the underlying order data is reliable.

**Acceptance criteria**

- Promotional messages are sent only when valid consent exists for the specific purpose and channel.
- Consent withdrawal is respected for future sends.
- Duplicate campaign sends are prevented by a database constraint or equivalent durable idempotency mechanism.
- Every campaign action and delivery outcome is auditable.
- Transactional OTP/order messages remain separate from promotional consent.

---

### 12.12 Phase completion rule

A phase is complete only when all of the following are true:

- [ ] Scope is implemented; unrelated features were not added.
- [ ] Database migrations are committed and work on a clean database.
- [ ] Backend validation and authorization are implemented.
- [ ] Unit tests cover important business rules.
- [ ] Integration tests cover database and API behavior.
- [ ] UI handles loading, empty, success and error states.
- [ ] Security gate for the phase passes.
- [ ] Existing tests still pass.
- [ ] README/API documentation is updated where needed.
- [ ] A human can demonstrate the acceptance criteria.
- [ ] Changes are committed in a small, understandable commit.

Do not begin the next phase while a critical acceptance criterion or security gate from the current phase is failing.


## 13. Testing strategy

### Unit tests

-   OTP expiry, attempt limits and one-time use.
-   Phone normalization.
-   DOB validation and date edge cases.
-   Activation key expiry, binding and one-time use.
-   Customization min/max/required validation.
-   Price calculation and tax rounding.
-   Order status transition rules.
-   Consent eligibility and opt-out behavior.

### Integration tests

-   Registration -\> OTP -\> customer session.
-   QR -\> activation key -\> table membership.
-   Menu -\> customization -\> order transaction.
-   Concurrent activation-key consumption.
-   Concurrent duplicate order submissions with same idempotency key.
-   Table closure while guests have carts.
-   Kitchen status update -\> customer/waiter event.
-   Birthday campaign eligibility and duplicate prevention.

### End-to-end tests

-   First-time guest ordering journey on a mobile viewport.
-   Returning guest ordering journey.
-   Two customers ordering at one table.
-   Waiter activation and closure.
-   Kitchen order acceptance and completion.
-   Customer opting out of promotions.

### Security tests

-   OTP brute-force and resend abuse.
-   Activation-key brute-force.
-   Cross-restaurant data access.
-   Unauthorized order access.
-   IDOR on table/order/menu IDs.
-   CSRF (if cookie auth).
-   XSS and injection.
-   Sensitive data leakage in logs and API responses.

------------------------------------------------------------------------

## 14. Success metrics

MVP operational metrics: - QR scans that reach the menu. - Registration
completion rate. - OTP delivery and verification success rate. - Median
time from QR scan to menu access. - Menu-to-cart conversion. -
Cart-to-order conversion. - Order submission failure/duplicate rate. -
Time from order placement to kitchen acceptance. - Time from ready to
served. - Order rejection/cancellation rate. - Table session activation
and closure success rate.

Promotion metrics (P1): - Percentage of customers with valid marketing
consent by channel. - Birthday campaign eligibility count. - Delivery
success/failure rate. - Opt-out rate. - Duplicate-send count (target:
zero).

Do not use DOB or other personal data in analytics dimensions unless
necessary and explicitly governed.

------------------------------------------------------------------------

## 15. Open product decisions

These should be confirmed before implementation or resolved with
explicit MVP defaults.

  -----------------------------------------------------------------------
  Decision                            Recommended MVP default
  ----------------------------------- -----------------------------------
  Is DOB mandatory?                   Product request says yes; validate
                                      necessity and explain purpose in
                                      privacy notice. Consider month/day
                                      only if full year is not needed.

  Is marketing consent mandatory?     No. Optional, unchecked by default
                                      and separate from transactional
                                      notifications.

  Customer identity scope             Global phone-based customer
                                      identity; restaurant-specific
                                      consent and activity.

  Can multiple guests order at one    Yes, separate customer memberships
  table?                              and orders within one table
                                      session.

  Can one guest place multiple        Yes.
  orders?                             

  Does one activation key admit one   Single-use key creates/joins a
  guest or a group?                   session; waiter can issue another
                                      key for additional guests.

  How long does activation key last?  5 minutes, configurable.

  How long does table session last?   Until waiter closes it; do not
                                      auto-close while active orders
                                      remain.

  Is payment in MVP?                  No, unless restaurant explicitly
                                      requires it. Track
                                      payment/settlement as a later
                                      module.

  Can guests see other guests'        Default: guests see their own
  orders?                             orders; table-wide visibility can
                                      be a restaurant setting.

  Tax/service charges                 Configurable by restaurant; confirm
                                      local tax requirements before
                                      launch.

  Birthday offer delivery             P1; channel-specific consent,
                                      provider integration and opt-out
                                      required.

  Multi-restaurant support            Schema and authorization ready from
                                      day one; operate one restaurant in
                                      initial pilot.
  -----------------------------------------------------------------------

------------------------------------------------------------------------

## 16. Definition of done for MVP

The MVP is ready for a restaurant pilot when:

-   [ ] Each table has a unique working QR code.
-   [ ] Guest can register with name, phone number and DOB.
-   [ ] OTP verification works with expiry, resend limits and attempt
    limits.
-   [ ] Returning guest can log in without creating a duplicate profile.
-   [ ] Marketing consent is optional and separately recorded.
-   [ ] Waiter can activate a table and provide a short-lived key.
-   [ ] Guest must have a valid customer session and table membership to
    order.
-   [ ] Multiple guests can join one table session.
-   [ ] Admin can manage menu categories, items and customizations.
-   [ ] Backend validates customization rules and recalculates price.
-   [ ] Guest can add items to cart and place multiple orders.
-   [ ] Duplicate submissions do not create duplicate orders.
-   [ ] Kitchen receives orders and can update statuses.
-   [ ] Waiter can see orders, mark served and close the table.
-   [ ] Closed sessions cannot accept new orders.
-   [ ] Customer/order data is isolated by restaurant and authorization
    scope.
-   [ ] DOB and phone are not exposed to kitchen/waiter screens
    unnecessarily.
-   [ ] Audit logs, monitoring, backups and restore procedure are in
    place.
-   [ ] Privacy notice, retention policy and applicable compliance
    review are complete.

------------------------------------------------------------------------

## 17. Final recommended implementation decisions

1.  Build a React + TypeScript mobile-first PWA and a Go modular
    monolith.
2.  Use PostgreSQL as the source of truth; Redis for rate limiting and
    ephemeral state.
3.  Separate customer authentication, table-session membership and staff
    authorization.
4.  Treat the QR token as table discovery, not authentication.
5.  Treat the waiter key as a short-lived, single-use table admission
    credential.
6.  Support multiple customers and multiple orders per table session.
7.  Model customizations relationally and snapshot all order
    names/prices.
8.  Calculate prices and validate every selection on the backend.
9.  Use idempotent order creation and transactional persistence.
10. Use WebSockets for updates, with REST reconciliation after
    reconnect.
11. Keep marketing consent separate from service authentication and
    transactional notifications.
12. Collect and protect DOB only for a clearly disclosed purpose;
    implement birthday promotions only for customers with valid consent.

## 18. AI-assisted incremental development workflow

### 18.1 How to use an AI coding assistant

The AI coding assistant must work as an implementation partner, not as an autonomous architect that rewrites the entire application.

For every task:

1. Give the assistant the current PRD and the exact phase/task being implemented.
2. Ask it to inspect the existing repository before proposing changes.
3. Ask for a short plan listing files to create/change, database changes, API changes, tests and security implications.
4. Review and approve the plan before implementation.
5. Ask it to implement only that task. Do not combine multiple phases into one prompt.
6. Ask it to run relevant formatting, linting, unit and integration tests.
7. Ask it to summarize changed files, migration impact, test results, security considerations and any unresolved assumptions.
8. Review the diff yourself. Do not accept code merely because the assistant says it is complete.
9. Commit the working increment before moving to the next task.

**Recommended task size:** one API endpoint or one small UI workflow plus its tests. If a task touches more than one domain module or requires a large number of unrelated files, split it.

### 18.2 Repository-level instructions for the AI assistant

Add an `AGENTS.md` or equivalent repository instruction file containing these rules:

- Read the PRD and relevant existing code before making changes.
- Preserve the existing architecture unless a change is explicitly approved.
- Use Go for backend code and TypeScript for frontend code.
- Keep the backend as a modular monolith.
- Use PostgreSQL migrations for schema changes.
- Keep business rules in backend/domain services, not only in UI components.
- Every tenant-owned database query must be scoped to the authenticated restaurant context.
- Never trust `restaurant_id`, role, price, order total, customer ID or status supplied by the browser without server-side authorization/validation.
- Use parameterized SQL.
- Do not store secrets, OTPs, activation keys or raw session tokens in source control or logs.
- Do not put customer session tokens in localStorage.
- Do not add new infrastructure, dependencies or architectural patterns without explaining why and obtaining approval.
- Do not introduce microservices, Kafka or Kubernetes for the MVP.
- Every bug fix must include a regression test where practical.
- Every new API must include request validation, authorization, error handling and tests.
- Never silently weaken a security check to make a test pass.
- Do not create fake production data or bypass authentication in production builds.
- If the PRD is ambiguous, state the ambiguity and propose the smallest safe assumption instead of inventing behavior.
- Do not refactor unrelated files or rewrite working modules without approval.

### 18.3 Reusable prompt — plan a task before coding

Use this prompt before each implementation task:

> We are building TableTap, a QR-based restaurant ordering SaaS. Read the PRD and inspect the current repository before making changes.
>
> Implement only: **[PHASE AND TASK ID / TASK NAME]**.
>
> Do not write code yet. First provide:
> 1. Your understanding of the expected behavior.
> 2. The exact files/modules likely to change.
> 3. Required API and database changes.
> 4. Validation and authorization rules.
> 5. Security risks and mitigations.
> 6. Unit, integration and end-to-end tests required.
> 7. Acceptance criteria that will prove the task works.
> 8. Any ambiguity or decision that needs my approval.
>
> Keep the current modular-monolith architecture. Do not implement future phases or unrelated refactors.

### 18.4 Reusable prompt — implement an approved task

> Implement the approved plan for **[PHASE AND TASK ID]** only.
>
> Constraints:
> - Follow the repository instructions and current PRD.
> - Keep the change small and focused.
> - Add or update database migrations where required.
> - Enforce authentication, authorization, tenant isolation and server-side validation.
> - Never trust client-supplied prices, roles, tenant IDs or state transitions.
> - Add tests for success, validation failure, unauthorized access and relevant edge cases.
> - Do not add unrelated features or dependencies.
> - Do not weaken existing security controls.
>
> After implementation, run the relevant formatter, linter and tests. Fix failures caused by your changes. Do not claim tests passed unless you actually ran them. Report changed files, migration steps, test commands/results, security checks and remaining limitations.

### 18.5 Reusable prompt — review security and code quality

> Review the current changes for **[PHASE AND TASK ID]** as a security-focused senior engineer.
>
> Inspect for:
> - Broken authentication or authorization.
> - Missing restaurant/tenant scoping.
> - IDOR and insecure direct object access.
> - SQL injection and unsafe input handling.
> - XSS, CSRF and unsafe cookie/CORS configuration where applicable.
> - OTP, activation-key or session-token leakage.
> - Rate-limit bypass and brute-force risks.
> - Race conditions, duplicate orders and non-atomic state changes.
> - Sensitive data in logs, API responses or analytics.
> - Missing tests and incorrect error handling.
>
> Do not change code yet. List findings by severity, explain the affected path and propose a minimal fix with a regression test for each finding.

### 18.6 Reusable prompt — test a completed phase

> Validate **[PHASE NUMBER AND NAME]** against its PRD acceptance criteria.
>
> 1. Identify each acceptance criterion.
> 2. Map it to an automated test or a reproducible manual test.
> 3. Run the relevant test commands.
> 4. Test unauthorized access and cross-restaurant access where applicable.
> 5. Test invalid input, expired credentials, duplicate requests and relevant race conditions.
> 6. Report PASS, FAIL or NOT TESTED for every criterion.
> 7. Do not mark the phase complete if a required test was not run or a security criterion failed.
>
> Do not add new features during validation. Report defects separately.

### 18.7 Suggested first implementation task sequence

Start with these small tasks rather than asking an AI assistant to build an entire phase in one request.

| Order | Task | Expected result |
|---:|---|---|
| 1 | Create repository structure and README | Project skeleton |
| 2 | Add frontend app and basic responsive shell | Frontend runs |
| 3 | Add Go server and health endpoints | Backend runs |
| 4 | Add PostgreSQL connection and migration runner | Migrations run |
| 5 | Add configuration validation and safe logging | Secure application baseline |
| 6 | Add CI formatting, linting and test jobs | Automated quality gate |
| 7 | Add restaurant model and bootstrap seed | Initial restaurant exists |
| 8 | Add staff user model and password hashing | Staff identity exists |
| 9 | Add staff login/logout and session middleware | Protected staff routes |
| 10 | Add role and tenant authorization middleware | Role/tenant isolation |
| 11 | Add dining table CRUD | Admin manages tables |
| 12 | Add opaque QR token generation and public lookup | QR opens correct table |
| 13 | Add OTP challenge model and provider interface | OTP foundation |
| 14 | Add OTP send and verify endpoints with limits | Phone verification works |
| 15 | Add customer sessions and logout | Guest identity works |
| 16 | Add waiter activation and one-time key consumption | Table admission works |
| 17 | Add menu categories/items | Admin menu management |
| 18 | Add customization groups/options | Menu configuration works |
| 19 | Add guest menu and item customization UI | Guest can configure items |
| 20 | Add cart and server-side order pricing | Accurate order preview |
| 21 | Add transactional, idempotent order creation | Durable order placement |
| 22 | Add kitchen order queue | Kitchen sees orders |
| 23 | Add waiter order/table dashboard | Waiter operates tables |
| 24 | Add order state machine and table closure | Full staff workflow |
| 25 | Add polling and then WebSocket updates | Live operational experience |
| 26 | Run security, restore and pilot checks | Pilot-ready MVP |

### 18.8 Definition of a good AI-generated change

A change is acceptable only if:

- It solves the requested task and nothing unrelated.
- It follows the existing architecture and naming conventions.
- It has clear error handling and input validation.
- It has tests that fail when the behavior is broken.
- It does not introduce a security regression.
- It does not contain hardcoded credentials, test bypasses or production shortcuts.
- It is understandable and maintainable by the project owner.
- Its behavior can be demonstrated locally.


## 19. Cross-phase security gates

Security is a continuous release condition. The following checklist applies across phases and supplements the security requirements in Sections 5 and 9.

### 19.1 Identity and session security

- [ ] Staff passwords are hashed using Argon2id or bcrypt with appropriate parameters.
- [ ] Customer OTPs are short-lived, single-use and stored only as protected verifiers.
- [ ] Staff and customer sessions are revocable and expire according to documented policy.
- [ ] Browser session credentials are not stored in localStorage.
- [ ] Production cookies use `Secure`, `HttpOnly` and an appropriate `SameSite` policy.
- [ ] CSRF protection is enabled for cookie-authenticated state-changing requests.
- [ ] Login, OTP send/verify and activation-key endpoints are rate-limited.
- [ ] Authentication errors do not disclose whether an account exists.

### 19.2 Authorization and tenant isolation

- [ ] Every protected endpoint authenticates the caller.
- [ ] Every staff endpoint enforces the required role.
- [ ] Every restaurant-owned resource is scoped to the caller's restaurant on the server.
- [ ] Guest order access is scoped to the authenticated customer or authorized table membership.
- [ ] WebSocket subscriptions enforce the same authorization rules as REST.
- [ ] Changing a UUID or URL parameter cannot expose another tenant's data.
- [ ] Frontend route hiding is never treated as authorization.

### 19.3 Input, API and browser security

- [ ] Request bodies, strings, quantities and numeric values have explicit limits.
- [ ] SQL is parameterized.
- [ ] User content is rendered safely and not interpreted as trusted HTML.
- [ ] CORS allows only the intended application origins.
- [ ] HTTPS is enforced in production.
- [ ] Security headers are configured for the deployed frontend/API topology.
- [ ] Secrets are provided through environment/secret management and never committed.
- [ ] Dependencies are reviewed and updated; avoid unnecessary packages.

### 19.4 Order and concurrency integrity

- [ ] Prices, taxes and totals are calculated on the backend.
- [ ] Order writes are transactional.
- [ ] Idempotency is enforced durably in PostgreSQL.
- [ ] Activation-key consumption is atomic.
- [ ] Only valid order status transitions are accepted.
- [ ] A closed table session cannot place a new order.
- [ ] Order snapshots preserve historical names and prices.
- [ ] Realtime events are published only after persistence.

### 19.5 Privacy, logging and operations

- [ ] DOB and phone number are collected only for documented purposes.
- [ ] Marketing consent is separate, optional, versioned and auditable.
- [ ] DOB is not visible to waiter or kitchen roles.
- [ ] Logs exclude OTPs, activation keys, cookies, authorization headers and unnecessary personal data.
- [ ] Audit logs record sensitive staff actions without recording secrets.
- [ ] Database backups are protected and restore-tested.
- [ ] Production and development credentials/environments are separate.
- [ ] Error reporting does not capture sensitive request bodies or headers.

### 19.6 Release blocking vulnerabilities

Do not launch or continue a pilot with any unresolved:
- Critical or high-severity authentication/authorization issue.
- Cross-restaurant data exposure.
- Unauthorized order creation or order modification.
- OTP or activation-key brute-force vulnerability.
- Duplicate order or incorrect price integrity issue.
- Sensitive credential or personal-data leakage.
- Unrecoverable database backup/restore failure.


**End of PRD**
