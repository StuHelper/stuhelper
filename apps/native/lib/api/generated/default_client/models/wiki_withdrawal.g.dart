// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'wiki_withdrawal.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

WikiWithdrawal _$WikiWithdrawalFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['id'],
    requiredKeys: const ['id'],
    disallowNullValues: const ['id'],
  );
  return WikiWithdrawal(id: json['id'] as String);
}

Map<String, dynamic> _$WikiWithdrawalToJson(WikiWithdrawal instance) =>
    <String, dynamic>{'id': instance.id};
