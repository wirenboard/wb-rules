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
