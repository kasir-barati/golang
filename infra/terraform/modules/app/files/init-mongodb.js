// Safe to run again: it only does what is still missing. The Job retries it until it succeeds.
const env = process.env;
const hosts = env.MONGODB_HOSTS.split(",");
const root = `root:${encodeURIComponent(env.MONGODB_ROOT_PASSWORD)}`;

const first = new Mongo(`mongodb://${root}@${hosts[0]}/?directConnection=true&authSource=admin`).getDB("admin");
try {
  first.runCommand({ replSetGetStatus: 1 });
} catch (error) {
  if (error.codeName !== "NotYetInitialized") throw error;
  first.runCommand({
    replSetInitiate: {
      _id: env.MONGODB_REPLICA_SET,
      members: hosts.map((host, i) => ({ _id: i, host })),
    },
  });
}

// Connecting to the replica set waits for a primary, which alone accepts writes.
const uri = `mongodb://${root}@${hosts.join(",")}/?replicaSet=${env.MONGODB_REPLICA_SET}&authSource=admin`;
const database = new Mongo(uri).getDB(env.MONGODB_DATABASE);
if (!database.getUser(env.MONGODB_USER)) {
  database.createUser({
    user: env.MONGODB_USER,
    pwd: env.MONGODB_PASSWORD,
    roles: [{ role: "readWrite", db: env.MONGODB_DATABASE }],
  });
}
