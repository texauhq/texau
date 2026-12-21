# Getting started

This guide takes you from nothing to a first enriched row on your own machine. You need Git, Make, Docker with Compose v2 and about 6 GB of memory for Docker.

## 1. Start TexAu

On the public repository page, choose **Code → HTTPS** and copy the URL. Replace `<clone-url>` below with that URL.

```sh
git clone '<clone-url>' texau
cd texau
make up
```

`make up` creates `.env` with random secrets, builds the images, and starts everything. The first build takes several minutes. When it ends, the web app is at `http://localhost:3000`.

If `make up` stops with a memory message, raise the memory limit in Docker Desktop. See [Troubleshooting](troubleshooting.md#not-enough-memory).

## 2. Create the admin account

Open `http://localhost:3000` and sign up. The first account is the admin. Later accounts are normal users.

## 3. Add your keys

Open `.env` and set `OPENROUTER_API_KEY`. Then run `make up` again so the backend reads it.

Next, connect RichAPI in the app:

1. Sign up at app.richapi.ai. A new account gets 100 free credits to test.
2. After the free credits, buy at least $50 of credits at $0.01 per credit.
3. In TexAu, open Integrations and add your RichAPI key.

Some templates need more keys. See [Keys](self-hosting.md#keys).

## 4. Run a template

1. Open the template gallery and pick a template. Good first choices are "Enrich Any URL to Find Name, Role, Company & Email", which needs only RichAPI, and "Automated Pre-Call Research for AEs".
2. Create a table from the template. It starts with one empty row.
3. Fill in the input columns of that row.
4. Run the row and watch the cells fill in.

The [templates list](templates.md) shows the keys and inputs of every template.

## Where to go next

- [Self-hosting guide](self-hosting.md) for URLs, email, storage, backups and upgrades.
- [Troubleshooting](troubleshooting.md) when something fails.
- [Developer guides](developers/README.md) to build your own templates and integrations.
