// Real owned-supervisor connection loss on either side of the release boundary.
import net from 'node:net';
import { syncBuiltinESMExports } from 'node:module';

const createConnection = net.createConnection;
net.createConnection = (path, ...args) => {
  const socket = createConnection(path, ...args);
  if (path === process.argv[2]) {
    const write = socket.write.bind(socket);
    socket.write = (value, ...options) => {
      if (typeof value !== 'string' || JSON.parse(value).type !== process.env.TEST_DISCONNECT_FRAME)
        return write(value, ...options);
      socket.destroy();
      const callback = options.findLast((item) => typeof item === 'function');
      if (callback) queueMicrotask(callback);
      return true;
    };
  }
  return socket;
};
syncBuiltinESMExports();
