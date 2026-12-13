# D1/D3 fixture validation

This test-only `controller.json` fixture was generated for disposable VM 114.
It is not a production schedule and was not sent to any lamp.

- Runtime source candidate: `e801e7317f529deeb7a394838575a44f3ba3fa4f`.
- Device model: `k7pro`, matching RC3 `domain.ModelPro`.
- `schedule_known`: true; schedule has 24 ordered hourly rows.
- Timezone: `Europe/Lisbon`.
- White channel: 5 at hour 18 and 10 at hour 19; other channels zero.
- Generator: `stage13-support/make-simulator-snapshot.py`.

The generated JSON was decoded into RC3's `domain.Snapshot` and checked with
the unchanged `Snapshot.Validate()` implementation. The temporary checker
reported:

    accepted by unchanged RC3 domain validation: model=k7pro rows=24 timezone=Europe/Lisbon white[18]=5 white[19]=10 schedule_known=true

The temporary checker was removed after validation. No image was rebuilt or
runtime source changed. The previous D1 container attempt exited before
application startup because its earlier fixture used the invalid model value
`pro`; no simulator command resulted from that attempt.
