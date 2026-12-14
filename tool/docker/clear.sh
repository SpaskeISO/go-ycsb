
for db in mysql mysql8 tidb
do
    docker-compose -f ${db}.yml down --remove-orphans
done

rm -rf ./data