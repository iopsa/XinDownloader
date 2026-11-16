module.exports = {
  apps: [
    {
      name: 'xinu-downloader',
      script: './xinu-downloader',
      cwd: '/home/downloader',
      instances: 1,
      exec_mode: 'fork',
      env: {
        PORT: 3005
      }
    }
  ]
};
