# Chat Service: Database Decision

The chat service stores chats in MongoDB, with the messages embedded in their chat.

## Why embed the messages

- A message and its reply are saved in one atomic write. With a separate collection, a new chat or a new exchange would need a transaction to avoid saving only part of it.
- A chat and its messages are one document, so there is no `chatId` reference to keep valid and no extra index.

## Tradeoff

- A chat cannot exceed MongoDB's 16 MB document limit. At about 4 KB per message and reply, that is around 4,000 exchanges. A write beyond the limit fails after the LLM call has already run.
- Large chats get more expensive to update.
- The chat list has to exclude `messages` with a projection.
- Querying messages on their own is harder.
- Incremental loading (for example, older messages on scroll) is not easy. [`$slice`](https://www.mongodb.com/docs/manual/reference/operator/projection/slice/) can return part of the array, but paging through it by cursor is clumsy and the database still reads the whole chat.
- Nothing in the database keeps the messages append-only. Any code allowed to update `chats` can insert, remove or reorder messages. A schema validator can check the shape of the resulting document, but not how it differs from the previous one.

If chats need to be unlimited, store messages in a separate collection or split each chat into buckets.

## Message order

`$push` appends to the end of the array, and one update is atomic. Pushing the message and reply together (with `$each`) keeps them next to each other, even if other requests write to the same chat.

The order is the order in which the writes happen, not in which the requests arrived. With two concurrent requests in one chat, the one whose LLM call finishes first is stored first.

## Protecting the data

- Only the chat repository writes to `chats`, and it only inserts chats and pushes messages.
- The database user of the service is not shared with other parts of the application.

This protects against other code, not against a bug in the repository itself. If the database has to enforce append-only, store messages as separate records and grant only insert and read on them.

## Should we switch to SQL?

Separate collections are normal in MongoDB, but they weaken the case for it.

|                                | MongoDB, embedded            | MongoDB, two collections     | PostgreSQL, two tables                                                                                                      |
| ------------------------------ | ---------------------------- | ---------------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| Saving a message and reply     | One atomic write             | Transaction                  | Transaction                                                                                                                 |
| Chat length                    | Capped by 16 MB              | No practical cap             | No practical cap                                                                                                            |
| Chat and message link          | Built into the document      | Enforced by the code         | Foreign key                                                                                                                 |
| Primary failover on Kubernetes | Replica set elects a new one | Replica set elects a new one | Needs an operator, such as [CloudNativePG](https://github.com/cloudnative-pg/cloudnative-pg/blob/main/docs/src/failover.md) |

With two related tables and a transaction, PostgreSQL is a very natural fit for the data. It would also be less work at the start, because the Go template the service is based on already uses Postgres. The price comes later: installing and testing an operator instead of writing a MongoDB replica set module.

- Choose MongoDB for its built-in failover or to practise it, embed the messages and accept the 16 MB limit.
- Choose PostgreSQL if there is no preference for MongoDB, and long chats or querying messages on their own are expected.

We stay with MongoDB and embed, because these two endpoints do not need anything relational.
