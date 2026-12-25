/* global defineRule, dev, log */

defineRule('mixedWhenChanged', {
  whenChanged: [
    'somedev/trigger',
    function () {
      return dev.somedev.watched;
    },
  ],
  then: function (newValue, devName, cellName) {
    var source = devName ? devName + '/' + cellName : 'function';
    log('mixedWhenChanged: ' + source + ' = ' + newValue);
  },
});

defineRule('twoFunctions', {
  whenChanged: [
    function () {
      return dev.somedev.first;
    },
    function () {
      return dev.somedev.second;
    },
  ],
  then: function (newValue) {
    log('twoFunctions: ' + newValue);
  },
});
