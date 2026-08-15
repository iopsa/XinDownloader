module.exports = {
  apps: [
    {
      name: 'xinu',
      script: 'index.js',
      cwd: '/home/downloader',
      instances: 1,
      exec_mode: 'fork',
      env: {
        NODE_ENV: 'production',
        PORT: 3005
      }
    }
  ]
};
